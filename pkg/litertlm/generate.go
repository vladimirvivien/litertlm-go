package litertlm

import (
	"cmp"
	"context"
	"fmt"
	"iter"
)

// Chunk is one piece of a streaming Generate or Chat response. On C API 1.2.0+,
// the final chunk may carry FinishReason and ExecutorStats.
type Chunk struct {
	Text          string
	Final         bool
	FinishReason  string
	ExecutorStats *ExecutorStats
}

// Generate runs synchronous inference for prompt and returns the assistant text.
func (c *Client) Generate(ctx context.Context, prompt string, opts ...RuntimeOption) (string, error) {
	return c.generateMulti(ctx, []Part{Text(prompt)}, resolveRuntimeConfig(opts))
}

// GenerateMulti is the multimodal sibling of Generate. parts may
// contain text, image, and audio Parts in any order; the model
// requires at least one text part to drive generation.
//
// The underlying C-side Conversation handle is created and destroyed
// for this single call.
func (c *Client) GenerateMulti(ctx context.Context, parts []Part, opts ...RuntimeOption) (string, error) {
	return c.generateMulti(ctx, parts, resolveRuntimeConfig(opts))
}

func (c *Client) generateMulti(ctx context.Context, parts []Part, cfg runtimeConfig) (string, error) {
	text, _, err := c.runConversation(ctx, parts, cfg)
	return text, err
}

func (c *Client) prepareConversationCall(ctx context.Context, parts []Part, cfg runtimeConfig) (string, OptionalArgs, Conversation, ConversationConfig, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", 0, 0, 0, err
		}
	}
	if cfg.hasPendingMessage {
		return "", 0, 0, 0, fmt.Errorf("litertlm: WithHasPendingMessage is only supported on Chat: %w", ErrInvalidArgument)
	}
	msgJSON, err := partsToConversationMessage(parts)
	if err != nil {
		return "", 0, 0, 0, err
	}
	optArgs, err := buildOptionalArgs(cfg)
	if err != nil {
		return "", 0, 0, 0, err
	}
	conv, convCfg, err := c.openConversation(cfg)
	if err != nil {
		optArgs.Delete()
		return "", 0, 0, 0, err
	}
	return msgJSON, optArgs, conv, convCfg, nil
}

// runConversation builds a temporary Conversation, sends the message,
// and returns the assistant's text plus a benchmark snapshot when the Client
// was constructed with WithBenchmarkEnabled.
func (c *Client) runConversation(ctx context.Context, parts []Part, cfg runtimeConfig) (string, *Benchmark, error) {
	if cfg.hasPendingMessage {
		return "", nil, fmt.Errorf("litertlm: WithHasPendingMessage is only supported on Chat: %w", ErrInvalidArgument)
	}
	release, err := c.acquireGate(ctx)
	if err != nil {
		return "", nil, err
	}
	defer release()
	return c.runConversationUngated(ctx, parts, cfg)
}

func (c *Client) runConversationUngated(ctx context.Context, parts []Part, cfg runtimeConfig) (string, *Benchmark, error) {
	msgJSON, optArgs, conv, convCfg, err := c.prepareConversationCall(ctx, parts, cfg)
	if err != nil {
		return "", nil, err
	}
	defer conv.Delete()
	defer convCfg.Delete()
	defer optArgs.Delete()

	stop := wireCancel(ctx, conv.Cancel)
	defer stop()

	raw, err := conv.SendMessage(msgJSON, "", optArgs)
	if err != nil {
		if ctx != nil {
			if cerr := ctx.Err(); cerr != nil {
				return "", nil, cerr
			}
		}
		return "", nil, fmt.Errorf("litertlm: Generate: %w", err)
	}
	text, err := assistantText(raw)
	if err != nil {
		return "", nil, err
	}
	return text, captureConversationBenchmark(c, conv), nil
}

// openConversation creates a fresh ConversationConfig + Conversation
// pair with cfg's per-call SessionConfig (sampler) attached.
// Caller must Delete both handles.
func (c *Client) openConversation(cfg runtimeConfig) (conv Conversation, convCfg ConversationConfig, err error) {
	sampler := cmp.Or(cfg.sampler, c.cfg.defaultSampler)

	var sessCfg SessionConfig
	if sampler != nil {
		sessCfg, err = NewSessionConfig()
		if err != nil {
			return 0, 0, err
		}
		defer sessCfg.Delete()
		if err = sessCfg.SetSamplerParams(*sampler); err != nil {
			return 0, 0, err
		}
	}

	constrained := cfg.constraintType != ConstraintNone
	if err = c.withEngine(func(engine Engine) error {
		var openErr error
		convCfg, openErr = NewConversationConfig(engine, sessCfg, "", "", "", constrained)
		if openErr != nil {
			return openErr
		}
		conv, openErr = engine.NewConversation(convCfg)
		if openErr != nil {
			convCfg.Delete()
			convCfg = 0
			return openErr
		}
		return nil
	}); err != nil {
		return 0, 0, err
	}
	return conv, convCfg, nil
}

// GenerateStream returns an iterator over response chunks. Cancelling
// ctx aborts the in-flight stream via Conversation.Cancel.
func (c *Client) GenerateStream(ctx context.Context, prompt string, opts ...RuntimeOption) iter.Seq2[Chunk, error] {
	return c.streamConversation(ctx, []Part{Text(prompt)}, resolveRuntimeConfig(opts))
}

// GenerateMultiStream is the multimodal sibling of GenerateStream.
// See GenerateMulti for parts semantics.
func (c *Client) GenerateMultiStream(ctx context.Context, parts []Part, opts ...RuntimeOption) iter.Seq2[Chunk, error] {
	return c.streamConversation(ctx, parts, resolveRuntimeConfig(opts))
}

// streamConversation drives a Conversation streaming send. On early break, it
// cancels the native stream and drains remaining chunks so conv.Delete() never
// races an active C++ callback.
func (c *Client) streamConversation(ctx context.Context, parts []Part, cfg runtimeConfig) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		if cfg.hasPendingMessage {
			yield(Chunk{}, fmt.Errorf("litertlm: WithHasPendingMessage is only supported on Chat: %w", ErrInvalidArgument))
			return
		}
		release, err := c.acquireGate(ctx)
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		defer release()

		msgJSON, optArgs, conv, convCfg, err := c.prepareConversationCall(ctx, parts, cfg)
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		defer conv.Delete()
		defer convCfg.Delete()
		defer optArgs.Delete()

		stop := wireCancel(ctx, conv.Cancel)
		defer stop()

		ch := conv.sendMessageStreamCh(msgJSON, "", optArgs, c.singleThreaded())
		broken := false
		for sc := range ch {
			if broken {
				continue
			}
			scErr := sc.Err
			if scErr != nil && ctx != nil {
				if cerr := ctx.Err(); cerr != nil {
					scErr = cerr
				}
			}
			chOut := Chunk{
				Text:         extractStreamChunkText(sc.Text),
				Final:        sc.Final,
				FinishReason: sc.FinishReason,
			}
			if sc.Final && sc.ExecutorStatsJSON != "" {
				chOut.ExecutorStats = parseExecutorStatsString(sc.ExecutorStatsJSON)
			}
			if !yield(chOut, scErr) {
				broken = true
				conv.Cancel()
				continue
			}
			if scErr != nil {
				broken = true
			}
		}
	}
}

// GenerateResponse is the rich-output sibling of Generate, wrapping the
// output text and optional captured benchmark metrics.
func (c *Client) GenerateResponse(ctx context.Context, prompt string, opts ...RuntimeOption) (*Response, error) {
	return c.generateMultiResponse(ctx, []Part{Text(prompt)}, resolveRuntimeConfig(opts))
}

// GenerateMultiResponse is the multimodal sibling of GenerateResponse.
// See GenerateMulti for parts semantics.
func (c *Client) GenerateMultiResponse(ctx context.Context, parts []Part, opts ...RuntimeOption) (*Response, error) {
	return c.generateMultiResponse(ctx, parts, resolveRuntimeConfig(opts))
}

func (c *Client) generateMultiResponse(ctx context.Context, parts []Part, cfg runtimeConfig) (*Response, error) {
	text, bench, err := c.runConversation(ctx, parts, cfg)
	if err != nil {
		return nil, err
	}
	return newTextResponse(text, bench), nil
}

// captureConversationBenchmark snapshots conv's BenchmarkInfo into a
// *Benchmark when c was constructed with WithBenchmarkEnabled.
// Returns nil otherwise.
func captureConversationBenchmark(c *Client, conv Conversation) *Benchmark {
	if c.cfg.benchmarkEnabled == nil || !*c.cfg.benchmarkEnabled {
		return nil
	}
	bi, err := conv.BenchmarkInfo()
	if err != nil {
		return nil
	}
	defer bi.Delete()
	return bi.Snapshot()
}

// wireCancel arranges for ctx cancellation to call cancelFn (typically
// Conversation.Cancel). Returns a stop function the caller defers to
// guarantee any in-flight cancelFn completes before the handle is deleted.
func wireCancel(ctx context.Context, cancelFn func()) (stop func()) {
	if ctx == nil || ctx.Done() == nil {
		return func() {}
	}
	done := make(chan struct{})
	stopAfter := context.AfterFunc(ctx, func() {
		defer close(done)
		cancelFn()
	})
	return func() {
		if !stopAfter() {
			<-done
		}
	}
}
