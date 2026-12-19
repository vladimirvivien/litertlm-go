package litertlm

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

// ToolEventKind identifies whether a ToolEvent marks the start or completion
// of a dispatched ManagedTool invocation.
type ToolEventKind string

const (
	ToolEventCall   ToolEventKind = "call"
	ToolEventResult ToolEventKind = "result"
)

// ToolEvent reports a single auto-dispatched tool invocation lifecycle transition.
type ToolEvent struct {
	Kind     ToolEventKind
	Hop      int // 1-indexed dispatch hop number.
	Call     ToolCall
	Result   any           // Set when Kind == ToolEventResult and Err == nil.
	Err      error         // Handler or argument-unmarshal error when Kind == ToolEventResult.
	Duration time.Duration // Elapsed invocation duration when Kind == ToolEventResult.
	Informed bool          // True if ToolPolicyInformOnError returned Err to the model.
}

const defaultMaxToolHops = 5

type chatTransport interface {
	SendMessage(messageJSON, extraContext string, opts OptionalArgs) (string, error)
	SendMessageStreamCh(messageJSON, extraContext string, opts OptionalArgs) <-chan StreamChunk
	Cancel()
}

var _ chatTransport = Conversation(0)

// ErrToolHopsExceeded matches errors returned when Chat.Send exceeds
// the dispatch hop cap. Use errors.As to a *ToolHopsError to inspect
// the partial last reply.
var ErrToolHopsExceeded = errors.New("litertlm: tool hops exceeded")

// ToolHopsError carries the last assistant reply and the cap that was reached.
type ToolHopsError struct {
	LastReply *Reply
	Hops      int
}

func (e *ToolHopsError) Error() string {
	return fmt.Sprintf("litertlm: tool hops exceeded (cap %d)", e.Hops)
}

func (e *ToolHopsError) Unwrap() error { return ErrToolHopsExceeded }

func (ch *Chat) effectiveMaxHops() int {
	return cmp.Or(ch.maxToolHops, defaultMaxToolHops)
}

type streamMeta struct {
	finishReason      string
	executorStatsJSON string
}

func (ch *Chat) streamWithDispatch(ctx context.Context, transport chatTransport, msgJSON string, cfg runtimeConfig, yield func(Chunk, error) bool) {
	optArgs, err := buildOptionalArgs(cfg)
	if err != nil {
		yield(Chunk{}, err)
		return
	}
	defer optArgs.Delete()

	maxHops := ch.effectiveMaxHops()

	for hop := 0; ; hop++ {
		var calls []ToolCall
		cancelled, meta, streamErr := ch.streamOne(ctx, transport, msgJSON, optArgs, &calls, yield)
		if cancelled || streamErr != nil {
			if streamErr != nil {
				yield(Chunk{}, streamErr)
			}
			return
		}

		if len(calls) == 0 {
			yield(Chunk{
				Text:          "",
				Final:         true,
				FinishReason:  meta.finishReason,
				ExecutorStats: parseExecutorStatsString(meta.executorStatsJSON),
			}, nil)
			return
		}

		reply := &Reply{toolCalls: calls}
		if hop >= maxHops {
			yield(Chunk{}, &ToolHopsError{LastReply: reply, Hops: maxHops})
			return
		}
		results, dispatchErr := ch.invokeOrInform(ctx, hop+1, calls, cfg.maxConcurrentTools)
		if dispatchErr != nil {
			yield(Chunk{}, dispatchErr)
			return
		}
		msgJSON, err = encodeToolResults(results)
		if err != nil {
			yield(Chunk{}, err)
			return
		}
	}
}

func (ch *Chat) streamOne(ctx context.Context, transport chatTransport, msgJSON string, opts OptionalArgs, calls *[]ToolCall, yield func(Chunk, error) bool) (bool, streamMeta, error) {
	stop := wireCancel(ctx, transport.Cancel)
	defer stop()

	chOut := transport.SendMessageStreamCh(msgJSON, "", opts)
	cancelled := false
	var meta streamMeta
	var streamErr error

	for sc := range chOut {
		if sc.Err != nil {
			if !cancelled {
				streamErr = sc.Err
			}
			cancelled = true
			continue
		}
		if cancelled {
			continue
		}
		if sc.Final {
			meta.finishReason = sc.FinishReason
			meta.executorStatsJSON = sc.ExecutorStatsJSON
		}
		text, chunkCalls := extractStreamEnvelope(sc.Text)
		if len(chunkCalls) > 0 {
			*calls = append(*calls, chunkCalls...)
		}
		if text == "" {
			continue
		}
		if !yield(Chunk{Text: text, Final: false}, nil) {
			cancelled = true
			transport.Cancel()
			continue
		}
	}
	if streamErr != nil {
		return false, streamMeta{}, streamErr
	}
	return cancelled, meta, nil
}

func (ch *Chat) send(ctx context.Context, transport chatTransport, msgJSON string, cfg runtimeConfig) (*Reply, error) {
	optArgs, err := buildOptionalArgs(cfg)
	if err != nil {
		return nil, err
	}
	defer optArgs.Delete()

	maxHops := ch.effectiveMaxHops()

	for hop := 0; ; hop++ {
		reply, err := sendOne(ctx, transport, msgJSON, optArgs)
		if err != nil {
			return nil, err
		}
		if !reply.HasToolCalls() || !ch.allCallsDispatchable(reply) || cfg.returnToolRequests {
			return reply, nil
		}
		if hop >= maxHops {
			return nil, &ToolHopsError{LastReply: reply, Hops: maxHops}
		}
		results, err := ch.invokeAll(ctx, hop+1, reply.toolCalls, cfg.maxConcurrentTools)
		if err != nil {
			return nil, err
		}
		msgJSON, err = encodeToolResults(results)
		if err != nil {
			return nil, err
		}
	}
}

func sendOne(ctx context.Context, transport chatTransport, msgJSON string, opts OptionalArgs) (*Reply, error) {
	stop := wireCancel(ctx, transport.Cancel)
	defer stop()

	raw, err := transport.SendMessage(msgJSON, "", opts)
	if err != nil {
		if ctx != nil {
			if cerr := ctx.Err(); cerr != nil {
				return nil, cerr
			}
		}
		return nil, fmt.Errorf("litertlm: send: %w", err)
	}
	return parseReply(raw)
}

func (ch *Chat) allCallsDispatchable(reply *Reply) bool {
	if len(ch.tools) == 0 || reply == nil {
		return false
	}
	for _, call := range reply.toolCalls {
		def, ok := ch.tools[call.Function.Name]
		if !ok {
			return false
		}
		if _, ok := def.(dispatchable); !ok {
			return false
		}
	}
	return true
}

func (ch *Chat) invokeAll(ctx context.Context, hop int, calls []ToolCall, maxConcurrent int) ([]toolResult, error) {
	return runDispatch(ctx, calls, maxConcurrent, func(callCtx context.Context, call ToolCall) (toolResult, error) {
		return ch.dispatchManaged(callCtx, hop, call)
	})
}

func (ch *Chat) invokeOrInform(ctx context.Context, hop int, calls []ToolCall, maxConcurrent int) ([]toolResult, error) {
	return runDispatch(ctx, calls, maxConcurrent, func(callCtx context.Context, call ToolCall) (toolResult, error) {
		return ch.dispatchOrInform(callCtx, hop, call)
	})
}

func (ch *Chat) dispatchManaged(ctx context.Context, hop int, call ToolCall) (toolResult, error) {
	return ch.invokeDispatchable(ctx, hop, ch.tools[call.Function.Name].(dispatchable), call)
}

func (ch *Chat) dispatchOrInform(ctx context.Context, hop int, call ToolCall) (toolResult, error) {
	def, ok := ch.tools[call.Function.Name]
	if !ok {
		return toolResult{
			name: call.Function.Name,
			response: map[string]any{
				"error":           fmt.Sprintf("tool %q is not registered", call.Function.Name),
				"available_tools": ch.dispatchableToolNames(),
			},
		}, nil
	}
	d, isD := def.(dispatchable)
	if !isD {
		return toolResult{
			name: call.Function.Name,
			response: map[string]any{
				"error": fmt.Sprintf("tool %q is not auto-dispatchable in a streaming turn", call.Function.Name),
			},
		}, nil
	}
	return ch.invokeDispatchable(ctx, hop, d, call)
}

func (ch *Chat) invokeDispatchable(ctx context.Context, hop int, d dispatchable, call ToolCall) (toolResult, error) {
	ch.toolObserver.emit(ToolEvent{
		Kind: ToolEventCall,
		Hop:  hop,
		Call: call,
	})
	start := time.Now()
	argsJSON, err := json.Marshal(call.Function.Arguments)
	if err != nil {
		wrapErr := fmt.Errorf("litertlm: tool %q: marshal args: %w", call.Function.Name, err)
		ch.toolObserver.emit(ToolEvent{
			Kind:     ToolEventResult,
			Hop:      hop,
			Call:     call,
			Err:      wrapErr,
			Duration: time.Since(start),
		})
		return toolResult{}, wrapErr
	}
	out, err := d.invoke(ctx, argsJSON)
	dur := time.Since(start)
	if err != nil {
		if d.policy() == ToolPolicyInformOnError {
			ch.toolObserver.emit(ToolEvent{
				Kind:     ToolEventResult,
				Hop:      hop,
				Call:     call,
				Err:      err,
				Duration: dur,
				Informed: true,
			})
			return toolResult{
				name:     call.Function.Name,
				response: map[string]any{"error": err.Error()},
			}, nil
		}
		ch.toolObserver.emit(ToolEvent{
			Kind:     ToolEventResult,
			Hop:      hop,
			Call:     call,
			Err:      err,
			Duration: dur,
		})
		return toolResult{}, fmt.Errorf("litertlm: tool %q: %w", call.Function.Name, err)
	}
	ch.toolObserver.emit(ToolEvent{
		Kind:     ToolEventResult,
		Hop:      hop,
		Call:     call,
		Result:   out,
		Duration: dur,
	})
	return toolResult{name: call.Function.Name, response: out}, nil
}

func runDispatch(ctx context.Context, calls []ToolCall, maxConcurrent int, perCall func(context.Context, ToolCall) (toolResult, error)) ([]toolResult, error) {
	if maxConcurrent <= 1 || len(calls) <= 1 {
		results := make([]toolResult, len(calls))
		for i, call := range calls {
			r, err := perCall(ctx, call)
			if err != nil {
				return nil, err
			}
			results[i] = r
		}
		return results, nil
	}

	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make([]toolResult, len(calls))
	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
	)
	sem := make(chan struct{}, maxConcurrent)
	for i, call := range calls {
		wg.Go(func() {
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-subCtx.Done():
				return
			}
			r, err := perCall(subCtx, call)
			if err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
			results[i] = r
		})
	}
	wg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}
	if outerErr := ctx.Err(); outerErr != nil {
		return nil, outerErr
	}
	return results, nil
}

func (ch *Chat) dispatchableToolNames() []string {
	names := make([]string, 0, len(ch.tools))
	for name, def := range ch.tools {
		if _, ok := def.(dispatchable); ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}
