package litertlm_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func TestLive_V091_BoundedQueueGate(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	t.Run("zero_fail_fast_and_ungated_metadata", func(t *testing.T) {
		client, err := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
			litertlm.WithMaxQueueDepth(0),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer func() { _ = client.Close() }()

		chat, err := client.NewChat(ctx)
		if err != nil {
			t.Fatalf("NewChat: %v", err)
		}

		if _, err := client.NewChat(ctx); !errors.Is(err, litertlm.ErrBusy) {
			t.Errorf("concurrent NewChat err = %v, want ErrBusy", err)
		}
		if _, err := client.Generate(ctx, "Hi."); !errors.Is(err, litertlm.ErrBusy) {
			t.Errorf("concurrent Generate err = %v, want ErrBusy", err)
		}
		if toks, err := client.Tokenize("hello world"); err != nil || len(toks) == 0 {
			t.Errorf("Tokenize while gate held = (%v, %v), want non-empty tokens", toks, err)
		}
		if caps, err := client.Capabilities(); err != nil || caps == nil {
			t.Errorf("Capabilities while gate held = (%v, %v), want non-nil caps", caps, err)
		}

		if err := chat.Close(); err != nil {
			t.Fatalf("chat.Close: %v", err)
		}

		if text, err := client.Generate(ctx, "Reply OK.", litertlm.WithMaxOutputTokens(4)); err != nil {
			t.Fatalf("Generate after chat.Close: %v", err)
		} else if strings.TrimSpace(text) == "" {
			t.Error("expected non-empty Generate response")
		}

		// GenerateData must acquire the gate once without self-deadlock on n=0.
		type simpleOut struct {
			Answer string `json:"answer"`
		}
		if _, err := litertlm.GenerateData[simpleOut](ctx, client, `Return JSON {"answer":"ok"}.`, litertlm.WithMaxOutputTokens(24)); err != nil {
			var gdErr *litertlm.GenerateDataError
			if !errors.As(err, &gdErr) || gdErr.Phase != "parse" {
				t.Fatalf("GenerateData with WithMaxQueueDepth(0) unexpected err = %v", err)
			}
			t.Logf("GenerateData completed without deadlock (parse phase on small model: %v)", gdErr.Err)
		}
	})

	t.Run("depth_one_queue_and_cancel", func(t *testing.T) {
		client, err := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
			litertlm.WithMaxQueueDepth(1),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer func() { _ = client.Close() }()

		chat, err := client.NewChat(ctx)
		if err != nil {
			t.Fatalf("NewChat: %v", err)
		}

		waitCtx, cancelWait := context.WithCancel(ctx)
		waitErrCh := make(chan error, 1)
		started := make(chan struct{})
		go func() {
			close(started)
			_, genErr := client.Generate(waitCtx, "Hi.", litertlm.WithMaxOutputTokens(4))
			waitErrCh <- genErr
		}()
		<-started

		// Probe until the waiter occupies queue slot 1 and the 3rd caller fails fast with ErrBusy.
		deadline := time.Now().Add(2 * time.Second)
		gotBusy := false
		for time.Now().Before(deadline) {
			if _, probeErr := client.NewChat(ctx); errors.Is(probeErr, litertlm.ErrBusy) {
				gotBusy = true
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if !gotBusy {
			cancelWait()
			_ = chat.Close()
			t.Fatal("expected 3rd caller to return ErrBusy while 1 chat is active and 1 caller waits")
		}

		cancelWait()
		if waitErr := <-waitErrCh; !errors.Is(waitErr, context.Canceled) {
			t.Errorf("canceled waiter err = %v, want context.Canceled", waitErr)
		}
		if err := chat.Close(); err != nil {
			t.Fatalf("chat.Close: %v", err)
		}

		if text, err := client.Generate(ctx, "Say hi.", litertlm.WithMaxOutputTokens(4)); err != nil {
			t.Fatalf("Generate after release: %v", err)
		} else if strings.TrimSpace(text) == "" {
			t.Error("expected non-empty reply after release")
		}
	})
}

func TestLive_V091_ChatBenchmarkAndObserver(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	t.Run("benchmark_disabled_returns_nil", func(t *testing.T) {
		client, err := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer func() { _ = client.Close() }()

		chat, err := client.NewChat(ctx)
		if err != nil {
			t.Fatalf("NewChat: %v", err)
		}
		defer func() { _ = chat.Close() }()

		if b, err := chat.Benchmark(); err != nil || b != nil {
			t.Errorf("Chat.Benchmark() with disabled benchmarks = (%v, %v), want (nil, nil)", b, err)
		}
	})

	t.Run("benchmark_enabled_and_standalone_tool", func(t *testing.T) {
		client, err := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
			litertlm.WithBenchmarkEnabled(),
		)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		defer func() { _ = client.Close() }()

		type addIn struct {
			A int `description:"first integer"`
			B int `description:"second integer"`
		}
		type addOut struct {
			Sum int `json:"sum"`
		}
		addTool, err := litertlm.NewTool("add_numbers", "Add two integers",
			func(_ context.Context, in addIn) (addOut, error) {
				return addOut{Sum: in.A + in.B}, nil
			})
		if err != nil {
			t.Fatalf("NewTool: %v", err)
		}

		var (
			mu     sync.Mutex
			events []litertlm.ToolEvent
		)
		chat, err := client.NewChat(ctx,
			litertlm.WithSystemPrompt("You are a calculator. Use add_numbers when asked to add integers."),
			litertlm.WithTool(addTool),
			litertlm.WithToolObserver(func(ev litertlm.ToolEvent) {
				mu.Lock()
				events = append(events, ev)
				mu.Unlock()
			}),
		)
		if err != nil {
			t.Fatalf("NewChat: %v", err)
		}
		defer func() { _ = chat.Close() }()

		reply, err := chat.Send(ctx, "Use add_numbers to compute 7 + 5.", litertlm.WithMaxOutputTokens(64))
		if err != nil {
			t.Fatalf("chat.Send: %v", err)
		}
		t.Logf("reply=%q tool_events=%d", reply.Text(), len(events))
		if len(events) > 0 {
			if len(events) < 2 || events[0].Kind != litertlm.ToolEventCall || events[1].Kind != litertlm.ToolEventResult {
				t.Errorf("unexpected tool event sequence: %+v", events)
			}
		} else {
			t.Logf("model answered directly without invoking add_numbers")
		}

		b, err := chat.Benchmark()
		if err != nil {
			t.Fatalf("chat.Benchmark: %v", err)
		}
		if b == nil {
			t.Fatal("expected non-nil Benchmark when WithBenchmarkEnabled is set")
		}
		t.Logf("Chat.Benchmark: prefill=%d decode=%d lastDecode=%.1f tok/s initToFirst=%v",
			b.TotalPrefillTokens(), b.TotalDecodeTokens(), b.LastDecodeTokensPerSec(), b.InitToFirstToken)
		if b.TotalPrefillTokens() <= 0 {
			t.Errorf("TotalPrefillTokens() = %d, want > 0", b.TotalPrefillTokens())
		}
		if b.TotalDecodeTokens() <= 0 {
			t.Errorf("TotalDecodeTokens() = %d, want > 0", b.TotalDecodeTokens())
		}
		if b.LastDecodeTokensPerSec() <= 0 {
			t.Errorf("LastDecodeTokensPerSec() = %v, want > 0", b.LastDecodeTokensPerSec())
		}
		_, minorVer, _, verErr := litertlm.APIVersion()
		if verErr == nil && minorVer >= 2 && b.InitToFirstToken <= 0 {
			t.Errorf("InitToFirstToken = %v, want > 0 on C API 1.2+", b.InitToFirstToken)
		}
	})
}

func TestLive_V091_AutoModalitiesAndCachedCapabilities(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	t.Run("text_model_cached_clone", func(t *testing.T) {
		client, err := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
			litertlm.WithAutoModalities(),
		)
		if err != nil {
			t.Fatalf("New(WithAutoModalities): %v", err)
		}
		defer func() { _ = client.Close() }()

		c1, err := client.Capabilities()
		if err != nil {
			t.Fatalf("Capabilities 1: %v", err)
		}
		origLen := len(c1.SupportedModalities)
		if origLen == 0 {
			t.Fatal("expected at least one modality")
		}
		origFirst := c1.SupportedModalities[0]
		c1.SupportedModalities[0] = litertlm.ModalityVideo

		c2, err := client.Capabilities()
		if err != nil {
			t.Fatalf("Capabilities 2: %v", err)
		}
		if c2.SupportedModalities[0] != origFirst {
			t.Errorf("Capabilities cache mutated across calls: got %v, want %v", c2.SupportedModalities[0], origFirst)
		}

		if _, err := client.Generate(ctx, "Say ok.", litertlm.WithMaxOutputTokens(4)); err != nil {
			t.Fatalf("Generate: %v", err)
		}
	})

	if mmPath := os.Getenv("LITERTLM_TEST_MULTIMODAL_MODEL"); mmPath != "" {
		t.Run("multimodal_model", func(t *testing.T) {
			client, err := litertlm.New(ctx,
				litertlm.WithLib(libDir),
				litertlm.WithModel(mmPath),
				litertlm.WithBackend("cpu"),
				litertlm.WithAutoModalities(),
			)
			if err != nil {
				t.Fatalf("New multimodal(WithAutoModalities): %v", err)
			}
			defer func() { _ = client.Close() }()

			caps, err := client.Capabilities()
			if err != nil {
				t.Fatalf("Capabilities: %v", err)
			}
			t.Logf("multimodal modalities=%v thinking=%v tools=%v",
				caps.SupportedModalities, caps.SupportsThinking, caps.SupportsFunctionCalling)
			if !caps.SupportsVision() {
				t.Errorf("expected multimodal model %s to report vision support", mmPath)
			}
			if _, err := client.Generate(ctx, "Hi.", litertlm.WithMaxOutputTokens(4)); err != nil {
				t.Fatalf("Generate: %v", err)
			}
		})
	}

	if embPath := os.Getenv("LITERTLM_TEST_EMBED_MODEL"); embPath != "" {
		t.Run("embedding_model", func(t *testing.T) {
			client, err := litertlm.NewEmbeddingClient(ctx,
				litertlm.WithLib(libDir),
				litertlm.WithModel(embPath),
				litertlm.WithBackend("cpu"),
				litertlm.WithAutoModalities(),
				litertlm.WithMaxQueueDepth(0),
			)
			if err != nil {
				t.Fatalf("NewEmbeddingClient: %v", err)
			}
			defer func() { _ = client.Close() }()

			c1, err := client.Capabilities()
			if err != nil {
				t.Fatalf("Capabilities 1: %v", err)
			}
			origFirst := c1.SupportedModalities[0]
			c1.SupportedModalities[0] = litertlm.ModalityVideo

			c2, err := client.Capabilities()
			if err != nil {
				t.Fatalf("Capabilities 2: %v", err)
			}
			if c2.SupportedModalities[0] != origFirst {
				t.Errorf("EmbeddingClient cache mutated: got %v, want %v", c2.SupportedModalities[0], origFirst)
			}
			vec, err := client.Embed(ctx, "test embedding")
			if err != nil {
				t.Fatalf("Embed: %v", err)
			}
			if len(vec) == 0 {
				t.Error("expected non-empty embedding vector")
			}
		})
	}
}
