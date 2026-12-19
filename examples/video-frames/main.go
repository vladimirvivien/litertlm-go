// video-frames sends a sequence of caller-sampled image frames (or synthetic
// RGB888 frames when -frames is omitted) as a VideoFrames multimodal Part to a
// video-capable .litertlm model via Chat.SendMulti.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	model := flag.String("model", "", "path to a video-capable .litertlm model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding LiteRT-LM shared libs (falls back to LITERTLM_LIB env)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu)")
	framePaths := flag.String("frames", "", "comma-separated paths to decoded frame images (omitted generates 2 synthetic RGB888 frames)")
	fps := flag.Float64("fps", 2.0, "sampling rate in frames per second for frames without explicit timestamps")
	prompt := flag.String("prompt", "Describe what changes across these video frames.", "instruction sent with the frames")
	maxTokens := flag.Int("max-tokens", 4096, "engine token budget")
	flag.Parse()

	ctx := context.Background()

	resolvedLib := *libPath
	if *getLib != "" {
		staged, err := litertlm.FetchLib(ctx, "", "", *getLib)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch library: %v\n", err)
			os.Exit(1)
		}
		resolvedLib = staged
	}

	resolvedModel := *model
	if resolvedModel == "" {
		resolvedModel = os.Getenv("LITERTLM_MODEL")
	}
	if *getModel != "" {
		staged, err := litertlm.FetchModel(ctx, *getModel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "fetch model: %v\n", err)
			os.Exit(1)
		}
		resolvedModel = staged
	}
	if resolvedModel == "" {
		fmt.Fprintln(os.Stderr, "--model or --get-model (or LITERTLM_MODEL env) is required")
		os.Exit(2)
	}

	var frames []litertlm.VideoFrame
	if strings.TrimSpace(*framePaths) != "" {
		for raw := range strings.SplitSeq(*framePaths, ",") {
			p := strings.TrimSpace(raw)
			if p == "" {
				continue
			}
			f, err := litertlm.VideoFrameFile(p, nil)
			if err != nil {
				fmt.Fprintf(os.Stderr, "frame %q: %v\n", p, err)
				os.Exit(1)
			}
			frames = append(frames, f)
		}
	} else {
		f1, err := litertlm.VideoFramePixels(solidRGB(16, 16, 255, 0, 0), 16, 16, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "synthetic frame 1: %v\n", err)
			os.Exit(1)
		}
		f2, err := litertlm.VideoFramePixels(solidRGB(16, 16, 0, 0, 255), 16, 16, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "synthetic frame 2: %v\n", err)
			os.Exit(1)
		}
		frames = []litertlm.VideoFrame{f1, f2}
	}

	videoPart, err := litertlm.VideoFrames(frames, fps)
	if err != nil {
		fmt.Fprintf(os.Stderr, "VideoFrames: %v\n", err)
		os.Exit(1)
	}

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx,
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend(*backend),
		litertlm.WithAutoModalities(),
		litertlm.WithMaxTokens(*maxTokens),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	chat, err := client.NewChat(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new chat: %v\n", err)
		os.Exit(1)
	}
	defer chat.Close()

	reply, err := chat.SendMulti(ctx, []litertlm.Part{
		videoPart,
		litertlm.Text(*prompt),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "send multi: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(strings.TrimSpace(reply.Text()))
}

func solidRGB(w, h int, r, g, b byte) []byte {
	buf := make([]byte, w*h*3)
	for i := 0; i < len(buf); i += 3 {
		buf[i] = r
		buf[i+1] = g
		buf[i+2] = b
	}
	return buf
}
