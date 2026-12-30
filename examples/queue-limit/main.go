// queue-limit demonstrates bounded concurrency and fail-fast backpressure
// using WithMaxQueueDepth and ErrBusy across concurrent Client.Generate calls.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"sync/atomic"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	model := flag.String("model", "", "path to .litertlm model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set (e.g. litert-community/gemma3-1b-it-int4)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding LiteRT-LM shared libs (falls back to LITERTLM_LIB env)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu)")
	queueDepth := flag.Int("queue-depth", 0, "waiting slots behind the active execution slot (0 = fail fast with ErrBusy)")
	workers := flag.Int("workers", 3, "number of concurrent Generate callers")
	prompt := flag.String("prompt", "Reply with one short sentence about Go concurrency.", "prompt sent by each worker")
	flag.Parse()

	if *workers < 1 {
		fmt.Fprintln(os.Stderr, "-workers must be >= 1")
		os.Exit(2)
	}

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

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx,
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend(*backend),
		litertlm.WithMaxQueueDepth(*queueDepth),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = client.Close() }()

	var (
		succeeded atomic.Int64
		busy      atomic.Int64
		failed    atomic.Int64
		wg        sync.WaitGroup
		start     = make(chan struct{})
	)

	for i := range *workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			text, genErr := client.Generate(ctx, *prompt, litertlm.WithMaxOutputTokens(32))
			switch {
			case genErr == nil:
				succeeded.Add(1)
				fmt.Printf("worker %d: ok (%d bytes)\n", id, len(text))
			case errors.Is(genErr, litertlm.ErrBusy):
				busy.Add(1)
				fmt.Printf("worker %d: rejected (ErrBusy)\n", id)
			default:
				failed.Add(1)
				fmt.Printf("worker %d: error: %v\n", id, genErr)
			}
		}(i + 1)
	}

	close(start)
	wg.Wait()

	fmt.Printf("Summary (queue-depth=%d, workers=%d): succeeded=%d busy=%d failed=%d\n",
		*queueDepth, *workers, succeeded.Load(), busy.Load(), failed.Load())
	if failed.Load() > 0 {
		os.Exit(1)
	}
}
