// gpu demonstrates GPU-accelerated local inference: configure a
// Client for the GPU backend, open a Chat (applying the model's chat
// template), and stream tokens from a single prompt.
//
// See README.md in this directory for prerequisites and usage.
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
	model := flag.String("model", "", "path to .litertlm model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set (e.g. litert-community/gemma3-1b-it-int4)")
	prompt := flag.String("prompt", "Summarise Go's approach to concurrency in one paragraph.", "prompt text")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding the unified LiteRT-LM shared library (and DXC DLLs on Windows; falls back to LITERTLM_LIB env)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	maxTokens := flag.Int("max", 1024, "max total tokens (prompt + output); must be >= the model's smallest prefill signature, typically 128")
	kvCache := flag.String("kv-cache", "", "experimental Artisan GPU KV cache type (default | int8; C API 1.2.0+)")
	headChunkMiB := flag.Int("head-chunk-mib", -2, "experimental Artisan GPU head-chunked attention MiB (< 0 disables, 0 autosizes, > 0 target MiB; C API 1.2.0+)")
	gpuIR := flag.Bool("gpu-ir", false, "experimental GPU IrModel execution path (C API 1.1.0+)")
	flag.Parse()

	visited := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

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

	opts := []litertlm.Option{
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend("gpu"),
		litertlm.WithMaxTokens(*maxTokens),
	}
	if *kvCache != "" {
		switch strings.ToLower(strings.TrimSpace(*kvCache)) {
		case "default":
			opts = append(opts, litertlm.WithKVCacheType(litertlm.KVCacheDefault))
		case "int8":
			opts = append(opts, litertlm.WithKVCacheType(litertlm.KVCacheInt8))
		default:
			fmt.Fprintf(os.Stderr, "invalid -kv-cache %q (use default | int8)\n", *kvCache)
			os.Exit(2)
		}
	}
	if visited["head-chunk-mib"] {
		opts = append(opts, litertlm.WithHeadChunkedAttentionMiB(*headChunkMiB))
	}
	if visited["gpu-ir"] {
		opts = append(opts, litertlm.WithGPUUseIRModel(*gpuIR))
	}

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx, opts...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = client.Close() }()

	chat, err := client.NewChat(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new chat: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = chat.Close() }()

	for chunk, err := range chat.SendStream(ctx, *prompt) {
		if err != nil {
			fmt.Fprintf(os.Stderr, "\nstream error: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(chunk.Text)
		if chunk.Final {
			fmt.Println()
		}
	}
}
