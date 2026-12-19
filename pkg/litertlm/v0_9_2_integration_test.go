package litertlm_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func TestLive_V092_GPUArtisanAndEmbeddingOptions(t *testing.T) {
	libDir, modelPath := requireTestModel(t)
	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	backend := os.Getenv("LITERTLM_TEST_BACKEND")
	if backend == "" {
		backend = "cpu"
	}

	if err := litertlm.Load(libDir, backend, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	maj, minVer, pat, err := litertlm.APIVersion()
	if err != nil {
		t.Fatalf("APIVersion: %v", err)
	}

	if minVer < 2 {
		es, esErr := litertlm.NewEngineSettings(modelPath, "cpu", nil, nil)
		if esErr != nil {
			t.Fatalf("NewEngineSettings: %v", esErr)
		}
		defer es.Delete()

		if callErr := es.SetHeadChunkedAttentionMiB(0); !errors.Is(callErr, litertlm.ErrUnimplemented) {
			t.Errorf("SetHeadChunkedAttentionMiB on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, callErr)
		}
		if callErr := es.SetKVCacheType(litertlm.KVCacheInt8); !errors.Is(callErr, litertlm.ErrUnimplemented) {
			t.Errorf("SetKVCacheType on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, callErr)
		}
		if minVer < 1 {
			if callErr := es.SetGPUUseIRModel(false); !errors.Is(callErr, litertlm.ErrUnimplemented) {
				t.Errorf("SetGPUUseIRModel on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, callErr)
			}
		}

		if embModel := os.Getenv("LITERTLM_TEST_EMBED_MODEL"); embModel != "" {
			ees, eesErr := litertlm.NewEmbeddingEngineSettings(embModel, "cpu", nil, nil)
			if eesErr != nil {
				t.Fatalf("NewEmbeddingEngineSettings: %v", eesErr)
			}
			defer ees.Delete()
			if callErr := ees.SetMinVisionTokensPerImage(0); !errors.Is(callErr, litertlm.ErrUnimplemented) {
				t.Errorf("SetMinVisionTokensPerImage on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, callErr)
			}
		}
		return
	}

	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend(backend),
		litertlm.WithGPUUseIRModel(false),
		litertlm.WithHeadChunkedAttentionMiB(0),
		litertlm.WithKVCacheType(litertlm.KVCacheInt8),
	)
	if err != nil {
		t.Fatalf("New(backend=%s, GPU Artisan opts): %v", backend, err)
	}
	defer func() { _ = client.Close() }()

	chat, err := client.NewChat(ctx, litertlm.WithThinking(litertlm.ThinkingConfig{Enabled: false}))
	if err != nil {
		t.Fatalf("NewChat: %v", err)
	}
	defer func() { _ = chat.Close() }()

	reply, err := chat.Send(ctx, "Reply with the single word: OK", litertlm.WithMaxOutputTokens(16))
	if err != nil {
		t.Fatalf("chat.Send: %v", err)
	}
	if reply.Text() == "" {
		t.Fatal("chat.Send returned empty text")
	}

	if embModel := os.Getenv("LITERTLM_TEST_EMBED_MODEL"); embModel != "" {
		ec, embErr := litertlm.NewEmbeddingClient(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(embModel),
			litertlm.WithBackend("cpu"),
			litertlm.WithMinVisionTokensPerImage(0),
		)
		if embErr != nil {
			t.Fatalf("NewEmbeddingClient(WithMinVisionTokensPerImage(0)): %v", embErr)
		}
		defer func() { _ = ec.Close() }()

		vec, eErr := ec.Embed(ctx, "LiteRT-LM video and embedding options")
		if eErr != nil {
			t.Fatalf("Embed: %v", eErr)
		}
		if len(vec) == 0 {
			t.Fatal("Embed returned empty vector")
		}

		frame, fErr := litertlm.VideoFramePixels([]byte{255, 0, 0}, 1, 1, nil)
		if fErr != nil {
			t.Fatalf("VideoFramePixels: %v", fErr)
		}
		vp, vErr := litertlm.VideoFrames([]litertlm.VideoFrame{frame}, nil)
		if vErr != nil {
			t.Fatalf("VideoFrames: %v", vErr)
		}
		if _, err := ec.EmbedMulti(ctx, []litertlm.Part{vp}); !errors.Is(err, litertlm.ErrInvalidArgument) {
			t.Errorf("EmbedMulti(VideoFrames) err = %v, want ErrInvalidArgument", err)
		}
	}
}

func TestLive_V092_VideoFrames(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test skipped in -short mode")
	}
	libDir := os.Getenv("LITERTLM_TEST_LIB")
	videoModel := os.Getenv("LITERTLM_TEST_VIDEO_MODEL")
	if libDir == "" || videoModel == "" {
		t.Skip("integration test requires LITERTLM_TEST_LIB and LITERTLM_TEST_VIDEO_MODEL")
	}

	ctx := context.Background()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(videoModel),
		litertlm.WithAutoModalities(),
		litertlm.WithMaxTokens(4096),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = client.Close() }()

	// Two tiny solid 2x2 RGB888 frames (red, blue).
	red := []byte{255, 0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0}
	blue := []byte{0, 0, 255, 0, 0, 255, 0, 0, 255, 0, 0, 255}
	f1, err := litertlm.VideoFramePixels(red, 2, 2, nil)
	if err != nil {
		t.Fatalf("VideoFramePixels 1: %v", err)
	}
	f2, err := litertlm.VideoFramePixels(blue, 2, 2, nil)
	if err != nil {
		t.Fatalf("VideoFramePixels 2: %v", err)
	}
	fps := 1.0
	vp, err := litertlm.VideoFrames([]litertlm.VideoFrame{f1, f2}, &fps)
	if err != nil {
		t.Fatalf("VideoFrames: %v", err)
	}

	chat, err := client.NewChat(ctx)
	if err != nil {
		t.Fatalf("NewChat: %v", err)
	}
	defer func() { _ = chat.Close() }()

	reply, err := chat.SendMulti(ctx, []litertlm.Part{
		vp,
		litertlm.Text("Briefly describe the colors shown across these frames."),
	}, litertlm.WithMaxOutputTokens(64))
	if err != nil {
		t.Fatalf("SendMulti(VideoFrames): %v", err)
	}
	if reply.Text() == "" {
		t.Fatal("SendMulti(VideoFrames) returned empty reply")
	}
	t.Logf("video reply: %q", reply.Text())
}
