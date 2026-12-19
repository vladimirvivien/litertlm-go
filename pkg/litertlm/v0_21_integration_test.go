package litertlm_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func TestLive_V021_CAPI120Features(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	if err := litertlm.Load(libDir, "cpu", ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	maj, minVer, pat, err := litertlm.APIVersion()
	if err != nil {
		t.Fatalf("APIVersion: %v", err)
	}
	t.Logf("Loaded LiteRT-LM C API %d.%d.%d", maj, minVer, pat)

	if minVer < 2 {
		assertUnimplemented := func(op string, callErr error) {
			t.Helper()
			if !errors.Is(callErr, litertlm.ErrUnimplemented) {
				t.Errorf("%s err = %v, want ErrUnimplemented on C API %d.%d.%d", op, callErr, maj, minVer, pat)
			}
			if _, ok := errors.AsType[*litertlm.CError](callErr); !ok {
				t.Errorf("%s err type = %T, want *CError", op, callErr)
			}
		}

		oa, oaErr := litertlm.NewOptionalArgs()
		if oaErr != nil {
			t.Fatalf("NewOptionalArgs: %v", oaErr)
		}
		defer oa.Delete()
		assertUnimplemented("OptionalArgs.SetHasPendingMessage", oa.SetHasPendingMessage(true))

		_, esErr := litertlm.NewEngineSettings(modelPath, "", nil, nil)
		assertUnimplemented("NewEngineSettings(default backend)", esErr)

		// Verify soft fallbacks for C API 1.2.0 stream/benchmark getters do not break older runtimes.
		client, newErr := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend("cpu"),
			litertlm.WithBenchmarkEnabled(),
		)
		if newErr != nil {
			t.Fatalf("New: %v", newErr)
		}
		defer func() { _ = client.Close() }()

		resp, genErr := client.GenerateResponse(ctx, "Say hi.", litertlm.WithMaxOutputTokens(4))
		if genErr != nil {
			t.Fatalf("GenerateResponse: %v", genErr)
		}
		if b := resp.Benchmark(); b != nil && b.InitToFirstToken != 0 {
			t.Errorf("InitToFirstToken = %v on C API %d.%d.%d, want 0", b.InitToFirstToken, maj, minVer, pat)
		}
		var sawFinal bool
		for ch, sErr := range client.GenerateStream(ctx, "Say hi.", litertlm.WithMaxOutputTokens(4)) {
			if sErr != nil {
				t.Fatalf("GenerateStream: %v", sErr)
			}
			if ch.Final {
				sawFinal = true
				if ch.FinishReason != "" {
					t.Errorf("FinishReason = %q on C API %d.%d.%d, want empty", ch.FinishReason, maj, minVer, pat)
				}
			}
		}
		if !sawFinal {
			t.Error("GenerateStream did not emit Final chunk")
		}
		return
	}

	// C API 1.2.0+: engine-default backend (""), cold-start InitToFirstToken,
	// FinishReason/ExecutorStats, canonical stream cancellation status code,
	// and multi-prefill HasPendingMessage.
	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend(""),
		litertlm.WithBenchmarkEnabled(),
	)
	if err != nil {
		t.Fatalf("New(WithBackend(\"\")): %v", err)
	}
	defer func() { _ = client.Close() }()

	resp, err := client.GenerateResponse(ctx, "Say hello.", litertlm.WithMaxOutputTokens(8))
	if err != nil {
		t.Fatalf("GenerateResponse: %v", err)
	}
	if b := resp.Benchmark(); b == nil {
		t.Fatal("expected non-nil Benchmark")
	} else {
		t.Logf("Benchmark: TotalInitTime=%v InitToFirstToken=%v TTFT=%v", b.TotalInitTime, b.InitToFirstToken, b.TimeToFirstToken)
		if b.InitToFirstToken <= 0 {
			t.Errorf("InitToFirstToken = %v, want > 0 on cold-start C API 1.2.0+ run", b.InitToFirstToken)
		}
	}

	chat, err := client.NewChat(ctx)
	if err != nil {
		t.Fatalf("NewChat: %v", err)
	}
	defer func() { _ = chat.Close() }()

	reply, err := chat.Send(ctx, "Reply with OK.", litertlm.WithMaxOutputTokens(8))
	if err != nil {
		t.Fatalf("chat.Send: %v", err)
	}
	t.Logf("Reply FinishReason=%q ExecutorStats=%+v Text=%q", reply.FinishReason(), reply.ExecutorStats(), reply.Text())
	if reply.FinishReason() != litertlm.FinishReasonStop {
		t.Errorf("Reply.FinishReason() = %q, want %q", reply.FinishReason(), litertlm.FinishReasonStop)
	}

	var (
		sawFinal    bool
		finalReason string
		finalStats  *litertlm.ExecutorStats
	)
	for ch, sErr := range chat.SendStream(ctx, "Count to 3.", litertlm.WithMaxOutputTokens(16)) {
		if sErr != nil {
			t.Fatalf("chat.SendStream: %v", sErr)
		}
		if ch.Final {
			sawFinal = true
			finalReason = ch.FinishReason
			finalStats = ch.ExecutorStats
		}
	}
	t.Logf("Stream final FinishReason=%q ExecutorStats=%+v", finalReason, finalStats)
	if !sawFinal || finalReason != litertlm.FinishReasonStop {
		t.Errorf("SendStream final = (sawFinal=%v, reason=%q), want (true, %q)", sawFinal, finalReason, litertlm.FinishReasonStop)
	}

	// Stream cancellation status code check via raw Conversation handle.
	t.Run("stream_cancel_status_code", func(t *testing.T) {
		cancelConvCfg, cfgErr := litertlm.NewConversationConfig(client.Engine(), 0, "", "", "", false)
		if cfgErr != nil {
			t.Fatalf("NewConversationConfig: %v", cfgErr)
		}
		defer cancelConvCfg.Delete()
		conv, convErr := client.Engine().NewConversation(cancelConvCfg)
		if convErr != nil {
			t.Fatalf("NewConversation: %v", convErr)
		}
		defer conv.Delete()

		opts, oaErr := litertlm.NewOptionalArgs()
		if oaErr != nil {
			t.Fatalf("NewOptionalArgs: %v", oaErr)
		}
		defer opts.Delete()
		if setErr := opts.SetMaxOutputTokens(128); setErr != nil {
			t.Fatalf("SetMaxOutputTokens: %v", setErr)
		}

		msg := `{"role":"user","content":"Write a detailed 300 word essay about distributed consensus protocols."}`
		chOut := conv.SendMessageStreamCh(msg, "", opts)
		cancelled := false
		var cancelErr error
		for sc := range chOut {
			if sc.Err != nil {
				cancelErr = sc.Err
				continue
			}
			if !cancelled && sc.Text != "" {
				cancelled = true
				conv.Cancel()
			}
		}
		if cancelErr == nil {
			t.Logf("stream finished before cancellation took effect (cancelled=%v)", cancelled)
		} else {
			t.Logf("stream cancel err: %v", cancelErr)
			if !errors.Is(cancelErr, litertlm.ErrCancelled) {
				t.Errorf("stream cancel err = %v, want errors.Is(_, ErrCancelled)", cancelErr)
			}
		}
	})

	// Multi-prefill HasPendingMessage check (may be unsupported by models whose
	// prompt template lacks single-turn rendering).
	t.Run("has_pending_message", func(t *testing.T) {
		mpChat, mpErr := client.NewChat(ctx)
		if mpErr != nil {
			t.Fatalf("NewChat(multi-prefill): %v", mpErr)
		}
		defer func() { _ = mpChat.Close() }()

		pendingReply, pErr := mpChat.Send(ctx, "Remember the codeword: FALCON.", litertlm.WithHasPendingMessage(true))
		if pErr != nil {
			if strings.Contains(strings.ToLower(pErr.Error()), "template") || errors.Is(pErr, litertlm.ErrUnimplemented) || errors.Is(pErr, litertlm.ErrInvalidArgument) {
				t.Skipf("model prompt template does not support has_pending_message: %v", pErr)
			}
			t.Fatalf("chat.Send(HasPendingMessage=true): %v", pErr)
		}
		if pendingReply.FinishReason() != litertlm.FinishReasonAppended || pendingReply.Text() != "" {
			t.Errorf("pendingReply = (finish=%q, text=%q), want (appended, \"\")", pendingReply.FinishReason(), pendingReply.Text())
		}

		followUp, fErr := mpChat.Send(ctx, "What was the codeword?", litertlm.WithMaxOutputTokens(16))
		if fErr != nil {
			t.Fatalf("chat.Send(follow-up): %v", fErr)
		}
		t.Logf("multi-prefill follow-up FinishReason=%q Text=%q", followUp.FinishReason(), followUp.Text())
		if followUp.FinishReason() != litertlm.FinishReasonStop {
			t.Errorf("followUp.FinishReason() = %q, want %q", followUp.FinishReason(), litertlm.FinishReasonStop)
		}
	})
}
