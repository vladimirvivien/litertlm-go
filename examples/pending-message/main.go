// pending-message demonstrates multi-prefill batching with
// WithHasPendingMessage(true) and inspects Reply.FinishReason() and
// Reply.ExecutorStats() (requires LiteRT-LM C API 1.2.0+).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	model := flag.String("model", "", "path to .litertlm model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set (e.g. litert-community/gemma3-1b-it-int4)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding LiteRT-LM shared libs (falls back to LITERTLM_LIB env)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu)")
	contextMsg := flag.String("context", "Context note: Project Orion launches on October 14 and targets Linux arm64.", "first prefill-only message")
	question := flag.String("question", "When does Project Orion launch and what platform does it target?", "second message that triggers decoding")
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

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	client, err := litertlm.New(ctx,
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend(*backend),
		litertlm.WithMaxTokens(2048),
	)
	if err != nil {
		fmt.Fprintf(os.Stderr, "new client: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = client.Close() }()

	chat, err := client.NewChat(ctx, litertlm.WithSystemPrompt("Answer concisely from the provided context."))
	if err != nil {
		fmt.Fprintf(os.Stderr, "new chat: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = chat.Close() }()

	fmt.Println("=== Turn 1 (prefill only via WithHasPendingMessage) ===")
	reply1, err := chat.Send(ctx, *contextMsg, litertlm.WithHasPendingMessage(true))
	if err != nil {
		if errors.Is(err, litertlm.ErrUnimplemented) {
			maj, minVer, pat, _ := litertlm.APIVersion()
			fmt.Printf("WithHasPendingMessage requires LiteRT-LM C API 1.2.0+ (loaded %d.%d.%d): %v\n",
				maj, minVer, pat, err)
			return
		}
		if ce, ok := errors.AsType[*litertlm.CError](err); ok {
			fmt.Fprintf(os.Stderr, "turn 1 CError op=%s code=%s (%d): %s\n",
				ce.Op, ce.Code, int(ce.Code), ce.Message)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "turn 1: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FinishReason: %q (appended=%v)\n",
		reply1.FinishReason(), reply1.FinishReason() == litertlm.FinishReasonAppended)

	fmt.Println("\n=== Turn 2 (decode over accumulated KV context) ===")
	reply2, err := chat.Send(ctx, *question)
	if err != nil {
		fmt.Fprintf(os.Stderr, "turn 2: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Reply: %s\n", reply2.Text())
	fmt.Printf("FinishReason: %q\n", reply2.FinishReason())
	if stats := reply2.ExecutorStats(); stats != nil {
		fmt.Printf("ExecutorStats: module=%q metrics=%d latencies=%d substats=%d\n",
			stats.ModuleName, len(stats.Metrics), len(stats.LatenciesUs), len(stats.Substats))
	} else {
		fmt.Println("ExecutorStats: none reported by runtime")
	}
}
