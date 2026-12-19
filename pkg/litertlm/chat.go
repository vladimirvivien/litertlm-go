package litertlm

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"slices"
	"sync"
)

// ToolCall is a function invocation requested by the model. Returned
// by Reply.ToolCalls() when the assistant's turn is a tool-call
// rather than free text.
type ToolCall struct {
	Type     string           `json:"type"` // always "function"
	Function ToolCallFunction `json:"function"`
}

// ToolCallFunction holds the parsed name and arguments of a tool call.
// String-typed Argument values are normalised to plain Go strings
// (Gemma 4 quote markers are stripped on parse).
type ToolCallFunction struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// Message is one message in a conversation history used by WithInitialMessages.
type Message struct {
	Role  string
	Parts []Part
}

// ChatOption configures a Chat at NewChat time.
type ChatOption func(*chatConfig)

type chatConfig struct {
	systemPrompt                    string
	systemPromptSet                 bool
	tools                           []ToolDefinition
	initialMessages                 []Message
	constrainedDecoding             bool
	constraintProvider              *ConstraintProviderType
	promptTemplate                  string
	thinking                        *ThinkingConfig
	maxToolHops                     int
	toolObserver                    func(ToolEvent)
	extraContextJSON                string
	filterChannelContentFromKVCache *bool
}

// WithSystemPrompt sets the system message for the conversation. Pass
// just the content — the C side wraps it in a {role,content} envelope itself.
func WithSystemPrompt(s string) ChatOption {
	return func(c *chatConfig) {
		c.systemPrompt = s
		c.systemPromptSet = true
	}
}

// WithTool attaches one or more ToolDefinitions to the chat.
func WithTool(defs ...ToolDefinition) ChatOption {
	return func(c *chatConfig) {
		c.tools = append(c.tools, defs...)
	}
}

// WithInitialMessages seeds the conversation with a prior history appended
// after any system prompt and before the first Send.
func WithInitialMessages(msgs []Message) ChatOption {
	return func(c *chatConfig) {
		c.initialMessages = slices.Clone(msgs)
	}
}

// WithConstrainedDecoding toggles the engine's constrained-decoding mode.
func WithConstrainedDecoding(on bool) ChatOption {
	return func(c *chatConfig) { c.constrainedDecoding = on }
}

// WithConstraintProvider selects the constrained-decoding grammar provider.
func WithConstraintProvider(provider ConstraintProviderType) ChatOption {
	return func(c *chatConfig) { c.constraintProvider = new(provider) }
}

// WithPromptTemplate overrides the model's default chat prompt template.
func WithPromptTemplate(tmpl string) ChatOption {
	return func(c *chatConfig) { c.promptTemplate = tmpl }
}

// WithThinking sets conversation-wide thinking/reasoning configuration.
func WithThinking(cfg ThinkingConfig) ChatOption {
	return func(c *chatConfig) { c.thinking = new(cfg) }
}

// WithExtraContext attaches an extra-context JSON string used in the
// conversation preface. Empty string is a no-op.
func WithExtraContext(extraContextJSON string) ChatOption {
	return func(c *chatConfig) { c.extraContextJSON = extraContextJSON }
}

// WithFilterChannelContentFromKVCache toggles whether reasoning-channel
// tokens (<|channel> ... <channel|>) are excluded from the KV cache.
func WithFilterChannelContentFromKVCache(on bool) ChatOption {
	return func(c *chatConfig) { c.filterChannelContentFromKVCache = new(on) }
}

// WithMaxToolHops caps the number of dispatch iterations Chat.Send runs
// when ManagedTools are registered. n <= 0 keeps the default of defaultMaxToolHops.
func WithMaxToolHops(n int) ChatOption {
	return func(c *chatConfig) {
		if n > 0 {
			c.maxToolHops = n
		}
	}
}

// WithToolObserver registers a callback invoked on every auto-dispatched tool
// call and result during Chat.Send, Chat.SendStream, Chat.SendMulti, and
// Chat.SendMultiStream. Calls are serialized across parallel tool workers.
func WithToolObserver(fn func(ToolEvent)) ChatOption {
	return func(c *chatConfig) { c.toolObserver = fn }
}

type toolObserverSink struct {
	mu sync.Mutex
	fn func(ToolEvent)
}

func (s *toolObserverSink) emit(ev ToolEvent) {
	if s == nil || s.fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fn(ev)
}

// Chat is a multi-turn conversation handle. It wraps a Conversation plus
// its ConversationConfig and surfaces high-level Send / SendStream /
// SendToolResult methods.
type Chat struct {
	cfg  ConversationConfig
	conv Conversation

	mu               sync.RWMutex
	inFlight         sync.WaitGroup
	closed           bool
	gateRelease      func()
	tools            map[string]ToolDefinition
	maxToolHops      int
	toolObserver     *toolObserverSink
	singleThreaded   bool
	benchmarkEnabled bool
}

type chatBuildSpec struct {
	cfg               chatConfig
	systemMessageJSON string
	toolsJSON         string
	messagesJSON      string
	registry          map[string]ToolDefinition
}

// NewChat creates a Chat rooted in the Client's engine. Caller must Close
// the returned Chat when done.
func (c *Client) NewChat(ctx context.Context, opts ...ChatOption) (*Chat, error) {
	return c.newChat(ctx, true, opts...)
}

func (c *Client) newChatUngated(ctx context.Context, opts ...ChatOption) (*Chat, error) {
	return c.newChat(ctx, false, opts...)
}

func (c *Client) newChat(ctx context.Context, useGate bool, opts ...ChatOption) (*Chat, error) {
	if err := c.withEngine(func(Engine) error { return nil }); err != nil {
		return nil, err
	}

	cfg := chatConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	registry, err := buildToolRegistry(cfg.tools)
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewChat: %w", err)
	}
	systemMessageJSON, err := encodeSystemPrompt(cfg)
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewChat: %w", err)
	}
	toolsJSON, err := encodeTools(cfg.tools)
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewChat: %w", err)
	}
	messagesJSON, err := encodeMessages(cfg.initialMessages)
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewChat: %w", err)
	}

	spec := chatBuildSpec{
		cfg:               cfg,
		systemMessageJSON: systemMessageJSON,
		toolsJSON:         toolsJSON,
		messagesJSON:      messagesJSON,
		registry:          registry,
	}

	var releaseGate func()
	if useGate {
		releaseGate, err = c.acquireGate(ctx)
		if err != nil {
			return nil, err
		}
	}

	return runCancellable(ctx,
		func() (*Chat, error) {
			ch, buildErr := c.buildChat(spec, releaseGate)
			if buildErr != nil && releaseGate != nil {
				releaseGate()
			}
			return ch, buildErr
		},
		func(ch *Chat) { _ = ch.Close() },
	)
}

func (c *Client) buildChat(spec chatBuildSpec, gateRelease func()) (*Chat, error) {
	var convCfg ConversationConfig
	var conv Conversation
	var singleThreaded bool
	err := c.withEngine(func(engine Engine) (err error) {
		var sessionConfig SessionConfig
		if c.cfg.defaultSampler != nil {
			var sc SessionConfig
			sc, err = NewSessionConfig()
			if err != nil {
				return fmt.Errorf("litertlm: NewChat: session config: %w", err)
			}
			defer sc.Delete()
			if err = sc.SetSamplerParams(*c.cfg.defaultSampler); err != nil {
				return fmt.Errorf("litertlm: NewChat: session config: %w", err)
			}
			sessionConfig = sc
		}

		convCfg, err = NewConversationConfig(engine, sessionConfig,
			spec.systemMessageJSON, spec.toolsJSON, spec.messagesJSON, spec.cfg.constrainedDecoding)
		if err != nil {
			return fmt.Errorf("litertlm: NewChat: %w", err)
		}
		defer func() {
			if err != nil {
				convCfg.Delete()
			}
		}()

		if spec.cfg.promptTemplate != "" {
			if err = convCfg.SetPromptTemplate(spec.cfg.promptTemplate); err != nil {
				return fmt.Errorf("litertlm: NewChat: %w", err)
			}
		}
		if spec.cfg.constraintProvider != nil {
			if err = convCfg.SetConstraintProvider(*spec.cfg.constraintProvider); err != nil {
				return fmt.Errorf("litertlm: NewChat: %w", err)
			}
		}
		if spec.cfg.thinking != nil {
			if err = convCfg.SetThinkingConfig(*spec.cfg.thinking); err != nil {
				return fmt.Errorf("litertlm: NewChat: %w", err)
			}
		}
		if err = convCfg.SetExtraContext(spec.cfg.extraContextJSON); err != nil {
			return fmt.Errorf("litertlm: NewChat: %w", err)
		}
		if spec.cfg.filterChannelContentFromKVCache != nil {
			if err = convCfg.SetFilterChannelContentFromKVCache(*spec.cfg.filterChannelContentFromKVCache); err != nil {
				return fmt.Errorf("litertlm: NewChat: %w", err)
			}
		}

		conv, err = engine.NewConversation(convCfg)
		if err != nil {
			return fmt.Errorf("litertlm: NewChat: %w", err)
		}
		singleThreaded = c.singleThreaded()
		return nil
	})
	if err != nil {
		return nil, err
	}

	var observer *toolObserverSink
	if spec.cfg.toolObserver != nil {
		observer = &toolObserverSink{fn: spec.cfg.toolObserver}
	}
	return &Chat{
		cfg:              convCfg,
		conv:             conv,
		gateRelease:      gateRelease,
		tools:            spec.registry,
		maxToolHops:      spec.cfg.maxToolHops,
		toolObserver:     observer,
		singleThreaded:   singleThreaded,
		benchmarkEnabled: c.cfg.benchmarkEnabled != nil && *c.cfg.benchmarkEnabled,
	}, nil
}

func buildToolRegistry(defs []ToolDefinition) (map[string]ToolDefinition, error) {
	registry := map[string]ToolDefinition{}
	for _, d := range defs {
		name := d.Name()
		if name == "" {
			return nil, fmt.Errorf("tool with empty name")
		}
		if _, dup := registry[name]; dup {
			return nil, fmt.Errorf("duplicate tool name %q", name)
		}
		registry[name] = d
	}
	return registry, nil
}

// Close cancels any in-flight work, waits for active calls to return, and
// releases the underlying Conversation and ConversationConfig.
// Safe to call multiple times or concurrently.
func (ch *Chat) Close() error {
	if ch == nil {
		return nil
	}
	ch.mu.Lock()
	if ch.closed {
		ch.mu.Unlock()
		return nil
	}
	ch.closed = true
	conv := ch.conv
	cfg := ch.cfg
	gateRelease := ch.gateRelease
	ch.conv = 0
	ch.cfg = 0
	ch.gateRelease = nil
	ch.mu.Unlock()

	if conv != 0 {
		conv.Cancel()
	}
	ch.inFlight.Wait()
	if conv != 0 {
		conv.Delete()
	}
	if cfg != 0 {
		cfg.Delete()
	}
	if gateRelease != nil {
		gateRelease()
	}
	return nil
}

// Conversation returns the underlying Conversation handle, or 0 if closed.
func (ch *Chat) Conversation() Conversation {
	if ch == nil {
		return 0
	}
	ch.mu.RLock()
	defer ch.mu.RUnlock()
	return ch.conv
}

func (ch *Chat) acquire() (Conversation, func(), error) {
	if ch == nil {
		return 0, nil, fmt.Errorf("litertlm: Chat is closed")
	}
	ch.mu.RLock()
	if ch.closed || ch.conv == 0 {
		ch.mu.RUnlock()
		return 0, nil, fmt.Errorf("litertlm: Chat is closed")
	}
	ch.inFlight.Add(1)
	conv := ch.conv
	ch.mu.RUnlock()
	return conv, ch.inFlight.Done, nil
}

// Clone returns a new Chat whose underlying Conversation mirrors ch's
// prefilled state. ch must outlive every clone derived from it.
func (ch *Chat) Clone() (*Chat, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return nil, err
	}
	defer release()

	ch.mu.RLock()
	tools := maps.Clone(ch.tools)
	hops := ch.maxToolHops
	observer := ch.toolObserver
	singleThreaded := ch.singleThreaded
	benchmarkEnabled := ch.benchmarkEnabled
	ch.mu.RUnlock()

	clonedConv, err := conv.Clone()
	if err != nil {
		return nil, fmt.Errorf("litertlm: Chat.Clone: %w", err)
	}
	return &Chat{
		conv:             clonedConv,
		tools:            tools,
		maxToolHops:      hops,
		toolObserver:     observer,
		singleThreaded:   singleThreaded,
		benchmarkEnabled: benchmarkEnabled,
	}, nil
}

// Benchmark snapshots the cumulative BenchmarkInfo recorded on this Chat
// across turns, or returns (nil, nil) if the parent Client was not created
// with WithBenchmarkEnabled. Caller does not manage any native handle.
func (ch *Chat) Benchmark() (*Benchmark, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	if !ch.benchmarkEnabled {
		return nil, nil
	}
	bi, err := conv.BenchmarkInfo()
	if err != nil {
		return nil, fmt.Errorf("litertlm: Chat.Benchmark: %w", err)
	}
	defer bi.Delete()
	return bi.Snapshot(), nil
}

// TokenCount returns the number of tokens currently held in this Chat's
// underlying conversation KV cache (prefill + decode).
func (ch *Chat) TokenCount() (int, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return 0, err
	}
	defer release()
	n, err := conv.TokenCount()
	if err != nil {
		return 0, fmt.Errorf("litertlm: Chat.TokenCount: %w", err)
	}
	return n, nil
}

func marshalUserTextMessage(op, message string) (string, error) {
	raw, err := json.Marshal(struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{
		Role:    "user",
		Content: message,
	})
	if err != nil {
		return "", fmt.Errorf("litertlm: %s: marshal: %w", op, err)
	}
	return string(raw), nil
}

// Send issues a user-role message and returns the assistant's Reply,
// running any registered ManagedTool dispatch loop automatically.
func (ch *Chat) Send(ctx context.Context, message string, opts ...RuntimeOption) (*Reply, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	msgJSON, err := marshalUserTextMessage("Send", message)
	if err != nil {
		return nil, err
	}
	return ch.send(ctx, conv, msgJSON, resolveRuntimeConfig(opts))
}

type singleThreadedConv struct{ Conversation }

func (s singleThreadedConv) SendMessageStreamCh(messageJSON, extraContext string, opts OptionalArgs) <-chan StreamChunk {
	return s.sendMessageStreamCh(messageJSON, extraContext, opts, true)
}

func (ch *Chat) streamTransport(conv Conversation) chatTransport {
	if ch.singleThreaded {
		return singleThreadedConv{conv}
	}
	return conv
}

// SendStream issues a user-role message and returns an iterator over
// streamed text chunks, transparently running ManagedTool dispatch hops.
func (ch *Chat) SendStream(ctx context.Context, message string, opts ...RuntimeOption) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		conv, release, err := ch.acquire()
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		defer release()
		msgJSON, err := marshalUserTextMessage("SendStream", message)
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		ch.streamWithDispatch(ctx, ch.streamTransport(conv), msgJSON, resolveRuntimeConfig(opts), yield)
	}
}

// SendMulti issues a multimodal user-role message and returns the assistant's Reply.
func (ch *Chat) SendMulti(ctx context.Context, parts []Part, opts ...RuntimeOption) (*Reply, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	if len(parts) == 0 {
		return nil, fmt.Errorf("litertlm: SendMulti: empty parts")
	}
	msgJSON, err := partsToConversationMessage(parts)
	if err != nil {
		return nil, fmt.Errorf("litertlm: SendMulti: %w", err)
	}
	return ch.send(ctx, conv, msgJSON, resolveRuntimeConfig(opts))
}

// SendMultiStream is the streaming sibling of SendMulti.
func (ch *Chat) SendMultiStream(ctx context.Context, parts []Part, opts ...RuntimeOption) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		conv, release, err := ch.acquire()
		if err != nil {
			yield(Chunk{}, err)
			return
		}
		defer release()
		if len(parts) == 0 {
			yield(Chunk{}, fmt.Errorf("litertlm: SendMultiStream: empty parts"))
			return
		}
		msgJSON, err := partsToConversationMessage(parts)
		if err != nil {
			yield(Chunk{}, fmt.Errorf("litertlm: SendMultiStream: %w", err))
			return
		}
		ch.streamWithDispatch(ctx, ch.streamTransport(conv), msgJSON, resolveRuntimeConfig(opts), yield)
	}
}

// SendToolResult sends a tool-role message back to the model with the
// result of executing the tool named `name`.
func (ch *Chat) SendToolResult(ctx context.Context, name string, result any, opts ...RuntimeOption) (*Reply, error) {
	conv, release, err := ch.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	msgJSON, err := encodeToolResults([]toolResult{{name: name, response: result}})
	if err != nil {
		return nil, fmt.Errorf("litertlm: SendToolResult: %w", err)
	}
	return ch.send(ctx, conv, msgJSON, resolveRuntimeConfig(opts))
}
