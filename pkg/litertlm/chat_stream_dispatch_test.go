package litertlm

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// chunk envelopes for the streaming tests
func textChunk(s string, final bool) StreamChunk {
	return StreamChunk{Text: textReply(s), Final: final}
}

func toolCallChunk(name string, args map[string]any) StreamChunk {
	return StreamChunk{Text: toolCallReply(name, args), Final: false}
}

func TestStream_TextOnly(t *testing.T) {
	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{{
			textChunk("hello", false),
			textChunk(" world", false),
			{Final: true},
		}},
	}
	ch := &Chat{conv: Conversation(1)}
	var got strings.Builder
	var sawFinal bool
	for chunk, err := range streamIter(ch, transport, `{"role":"user","content":"hi"}`) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		got.WriteString(chunk.Text)
		if chunk.Final {
			sawFinal = true
		}
	}
	if !sawFinal {
		t.Error("stream did not yield Final")
	}
	if got.String() != "hello world" {
		t.Errorf("text = %q, want %q", got.String(), "hello world")
	}
}

func TestStream_DispatchesManagedTool(t *testing.T) {
	c := &Client{}
	add := newAddTool(t, c)
	registry, _ := buildToolRegistry([]ToolDefinition{add})
	ch := &Chat{conv: Conversation(1), tools: registry}

	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			// Turn 1: model emits a tool_call mid-stream
			{
				toolCallChunk("add", map[string]any{"A": 2, "B": 3}),
				{Final: true},
			},
			// Turn 2: model streams the post-tool text reply
			{
				textChunk("The sum is 5.", false),
				{Final: true},
			},
		},
	}

	var got strings.Builder
	for chunk, err := range streamIter(ch, transport, `{"role":"user","content":"add 2 and 3"}`) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		got.WriteString(chunk.Text)
	}
	if got.String() != "The sum is 5." {
		t.Errorf("post-dispatch text = %q, want %q", got.String(), "The sum is 5.")
	}
	if len(transport.sentMsgs) != 2 {
		t.Fatalf("transport saw %d messages, want 2", len(transport.sentMsgs))
	}
	if !strings.Contains(transport.sentMsgs[1], `"role":"tool"`) {
		t.Errorf("transport[1] missing tool-role result: %s", transport.sentMsgs[1])
	}
}

func TestStream_NonDispatchableToolInforms(t *testing.T) {
	c := &Client{}
	add := newAddTool(t, c)
	registry, _ := buildToolRegistry([]ToolDefinition{
		add,
		NewRawTool("manual_tool", "desc", nil),
	})
	ch := &Chat{conv: Conversation(1), tools: registry}

	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			// Turn 1: model calls a tool with no auto-dispatch
			// handler (RawTool) and one the registry doesn't know
			// at all (hallucinated name).
			{
				toolCallChunk("manual_tool", map[string]any{}),
				toolCallChunk("ghost_tool", map[string]any{}),
				{Final: true},
			},
			// Turn 2: model receives the inform-back and replies.
			{
				textChunk("Sorry, neither tool is available.", false),
				{Final: true},
			},
		},
	}

	var got strings.Builder
	for chunk, err := range streamIter(ch, transport, `{}`) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		got.WriteString(chunk.Text)
	}
	if !strings.Contains(got.String(), "neither tool is available") {
		t.Errorf("post-inform text = %q, want model recovery line", got.String())
	}
	if len(transport.sentMsgs) != 2 {
		t.Fatalf("transport saw %d messages, want 2", len(transport.sentMsgs))
	}
	informBack := transport.sentMsgs[1]
	if !strings.Contains(informBack, `"role":"tool"`) {
		t.Errorf("transport[1] missing tool-role: %s", informBack)
	}
	if !strings.Contains(informBack, "not auto-dispatchable") {
		t.Errorf("transport[1] missing RawTool inform-back: %s", informBack)
	}
	if !strings.Contains(informBack, "not registered") {
		t.Errorf("transport[1] missing unknown-tool inform-back: %s", informBack)
	}
	// `add` is dispatchable; expect its name surfaced as an alternative.
	if !strings.Contains(informBack, `"available_tools":["add"]`) {
		t.Errorf("transport[1] missing available_tools list: %s", informBack)
	}
}

func TestStream_HopCapExceeded(t *testing.T) {
	c := &Client{}
	add := newAddTool(t, c)
	registry, _ := buildToolRegistry([]ToolDefinition{add})
	ch := &Chat{conv: Conversation(1), tools: registry, maxToolHops: 2}

	loopCall := func() []StreamChunk {
		return []StreamChunk{
			toolCallChunk("add", map[string]any{"A": 1, "B": 1}),
			{Final: true},
		}
	}
	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			loopCall(), loopCall(), loopCall(), loopCall(), loopCall(),
		},
	}

	var gotErr error
	for chunk, err := range streamIter(ch, transport, `{}`) {
		if err != nil {
			gotErr = err
			break
		}
		_ = chunk
	}
	if _, ok := errors.AsType[*ToolHopsError](gotErr); !ok {
		t.Errorf("err = %v, want *ToolHopsError", gotErr)
	}
}

func TestStream_ToolCallChunkHasTextToo(t *testing.T) {
	c := &Client{}
	add := newAddTool(t, c)
	registry, _ := buildToolRegistry([]ToolDefinition{add})
	ch := &Chat{conv: Conversation(1), tools: registry}

	// Chunk envelope with BOTH content[text] AND tool_calls in the same envelope.
	mixedChunk := StreamChunk{
		Text: `{"role":"assistant","content":[{"type":"text","text":"Let me add those."}],"tool_calls":[{"type":"function","function":{"name":"add","arguments":{"A":2,"B":3}}}]}`,
	}
	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			{mixedChunk, {Final: true}},
			{textChunk("Done: 5.", false), {Final: true}},
		},
	}

	var got strings.Builder
	for chunk, err := range streamIter(ch, transport, `{}`) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		got.WriteString(chunk.Text)
	}
	// The pre-dispatch text should appear, then the post-dispatch text.
	if !strings.Contains(got.String(), "Let me add those.") {
		t.Errorf("missing pre-dispatch text: %q", got.String())
	}
	if !strings.Contains(got.String(), "Done: 5.") {
		t.Errorf("missing post-dispatch text: %q", got.String())
	}
	_ = c
}

// streamIter is a tiny adapter that invokes streamWithDispatch as an
// iter.Seq2[Chunk, error]. Tests use this instead of going through
// Chat.SendStream so they can inject a stub transport.
func streamIter(ch *Chat, transport chatTransport, msgJSON string) func(yield func(Chunk, error) bool) {
	return func(yield func(Chunk, error) bool) {
		ch.streamWithDispatch(context.Background(), transport, msgJSON, runtimeConfig{}, yield)
	}
}

type cancelDrainTransport struct {
	cancelled atomic.Bool
	drained   chan struct{}
	mu        sync.Mutex
	sent      int
}

func (f *cancelDrainTransport) SendMessage(string, string, OptionalArgs) (string, error) {
	return "", nil
}

func (f *cancelDrainTransport) Cancel() { f.cancelled.Store(true) }

func (f *cancelDrainTransport) SendMessageStreamCh(string, string, OptionalArgs) <-chan StreamChunk {
	ch := make(chan StreamChunk)
	go func() {
		defer close(ch)
		defer close(f.drained)
		for range 50 {
			if f.cancelled.Load() {
				ch <- StreamChunk{Final: true}
				return
			}
			ch <- textChunk("tok ", false)
			f.mu.Lock()
			f.sent++
			f.mu.Unlock()
		}
		ch <- StreamChunk{Final: true}
	}()
	return ch
}

func TestStream_EarlyBreakCancelsAndDrains(t *testing.T) {
	transport := &cancelDrainTransport{drained: make(chan struct{})}
	ch := &Chat{conv: Conversation(1)}

	count := 0
	for chunk, err := range streamIter(ch, transport, `{}`) {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if chunk.Text != "" {
			count++
			break
		}
	}
	if count != 1 {
		t.Fatalf("yielded %d chunks, want 1", count)
	}
	if !transport.cancelled.Load() {
		t.Error("expected transport.Cancel() on early break")
	}
	select {
	case <-transport.drained:
	case <-time.After(time.Second):
		t.Fatal("producer goroutine did not drain/exit after early break")
	}
}

func TestStream_FinishReasonAndExecutorStatsFinalOnly(t *testing.T) {
	c := &Client{}
	add := newAddTool(t, c)
	registry, _ := buildToolRegistry([]ToolDefinition{add})
	ch := &Chat{conv: Conversation(1), tools: registry}

	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			{
				toolCallChunk("add", map[string]any{"A": 2, "B": 3}),
				{Final: true, FinishReason: "intermediate_stop", ExecutorStatsJSON: `{"module_name":"HOP0","metrics":{"steps":1}}`},
			},
			{
				textChunk("5", false),
				{Final: true, FinishReason: FinishReasonStop, ExecutorStatsJSON: `{"module_name":"LLM","metrics":{"plain_steps":4}}`},
			},
		},
	}

	var chunks []Chunk
	for chunk, err := range streamIter(ch, transport, `{}`) {
		if err != nil {
			t.Fatalf("stream error: %v", err)
		}
		chunks = append(chunks, chunk)
	}
	if len(chunks) != 2 {
		t.Fatalf("got %d chunks, want 2", len(chunks))
	}
	if chunks[0].Final || chunks[0].FinishReason != "" || chunks[0].ExecutorStats != nil {
		t.Errorf("non-final chunk leaked metadata: %+v", chunks[0])
	}
	final := chunks[1]
	if !final.Final || final.FinishReason != FinishReasonStop || final.ExecutorStats == nil || final.ExecutorStats.ModuleName != "LLM" || final.ExecutorStats.Metrics["plain_steps"] != 4 {
		t.Errorf("final chunk metadata mismatch: %+v", final)
	}

	// Appended empty turn yields Final chunk with FinishReasonAppended.
	appendedTransport := &fakeTransport{
		streamReplies: [][]StreamChunk{{
			{Final: true, FinishReason: FinishReasonAppended},
		}},
	}
	var appChunks []Chunk
	for chunk, err := range streamIter(&Chat{conv: Conversation(1)}, appendedTransport, `{}`) {
		if err != nil {
			t.Fatalf("appended stream error: %v", err)
		}
		appChunks = append(appChunks, chunk)
	}
	if len(appChunks) != 1 || !appChunks[0].Final || appChunks[0].Text != "" || appChunks[0].FinishReason != FinishReasonAppended || appChunks[0].ExecutorStats != nil {
		t.Errorf("appended stream chunks = %+v", appChunks)
	}
}

func TestStream_ToolObserver(t *testing.T) {
	wantErr := errors.New("stream tool error")
	failTool, err := NewTool("sfail", "fails in stream", func(_ context.Context, _ addIn) (addOut, error) {
		return addOut{}, wantErr
	}, WithToolPolicy(ToolPolicyInformOnError))
	if err != nil {
		t.Fatalf("NewTool: %v", err)
	}
	reg, _ := buildToolRegistry([]ToolDefinition{failTool})
	var events []ToolEvent
	ch := &Chat{
		conv:         Conversation(1),
		tools:        reg,
		toolObserver: &toolObserverSink{fn: func(ev ToolEvent) { events = append(events, ev) }},
	}

	transport := &fakeTransport{
		streamReplies: [][]StreamChunk{
			{toolCallChunk("sfail", map[string]any{"a": 1, "b": 2}), {Final: true}},
			{textChunk("handled", false), {Final: true}},
		},
	}

	var got strings.Builder
	for chunk, sErr := range streamIter(ch, transport, `{}`) {
		if sErr != nil {
			t.Fatalf("stream error: %v", sErr)
		}
		got.WriteString(chunk.Text)
	}
	if got.String() != "handled" {
		t.Errorf("text = %q, want handled", got.String())
	}
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2: %+v", len(events), events)
	}
	if events[0].Kind != ToolEventCall || events[0].Hop != 1 || events[0].Call.Function.Name != "sfail" {
		t.Errorf("events[0] = %+v", events[0])
	}
	if events[1].Kind != ToolEventResult || events[1].Hop != 1 || !errors.Is(events[1].Err, wantErr) || !events[1].Informed {
		t.Errorf("events[1] = %+v", events[1])
	}
}
