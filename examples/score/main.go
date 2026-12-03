// score demonstrates candidate-completion text scoring: prefill the prompt,
// then score one candidate (C API 1.0+) or multiple single-token candidates
// (C API 1.1.0+) and inspect log-probability scores and tokenized lengths.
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
	model := flag.String("model", "", "path to .litertlm model file")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set (e.g. litert-community/gemma3-1b-it-int4)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.20.0 or v0.19.1)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu)")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding the LiteRT-LM shared libraries (falls back to LITERTLM_LIB env)")
	prompt := flag.String("prompt", "The capital of France is", "prefilled prompt")
	target := flag.String("target", " Paris.", "single candidate completion to score")
	targets := flag.String("targets", "", "optional comma-separated single-token candidates (requires C API 1.1.0+)")
	maxTokens := flag.Int("max", 2048, "max total tokens (prompt + output)")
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

	if err := litertlm.Load(resolvedLib, *backend, ""); err != nil {
		fmt.Fprintf(os.Stderr, "load: %v\n", err)
		os.Exit(1)
	}
	defer litertlm.Close()
	litertlm.SetMinLogLevel(litertlm.LogQuiet)

	settings, err := litertlm.NewEngineSettings(resolvedModel, *backend, nil, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "settings: %v\n", err)
		os.Exit(1)
	}
	defer settings.Delete()
	if err = settings.SetMaxNumTokens(*maxTokens); err != nil {
		fmt.Fprintf(os.Stderr, "set max tokens: %v\n", err)
		os.Exit(1)
	}

	engine, err := litertlm.NewEngine(settings)
	if err != nil {
		fmt.Fprintf(os.Stderr, "engine: %v\n", err)
		os.Exit(1)
	}
	defer engine.Delete()

	session, err := engine.NewSession(0)
	if err != nil {
		fmt.Fprintf(os.Stderr, "session: %v\n", err)
		os.Exit(1)
	}
	defer session.Delete()

	// Prefill must run before scoring so the engine has the context
	// against which to score the candidate.
	in, err := litertlm.NewTextInputString(*prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "create input: %v\n", err)
		os.Exit(1)
	}
	defer in.Delete()

	if perr := session.RunPrefill([]litertlm.InputData{in}); perr != nil {
		fmt.Fprintf(os.Stderr, "prefill: %v\n", perr)
		os.Exit(1)
	}

	// C API 1.0.0 accepts one multi-token candidate; C API 1.1.0+ (v0.20.0+)
	// also accepts multiple single-token targets scored from one decode step.
	candidates := []string{*target}
	if *targets != "" {
		candidates = strings.Split(*targets, ",")
	}

	resp, err := session.ScoreTexts(candidates, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "score: %v\n", err)
		os.Exit(1)
	}
	defer resp.Delete()

	fmt.Printf("prompt:     %q\n", *prompt)
	fmt.Printf("candidates: %q\n", candidates)
	for i := 0; i < resp.NumCandidates(); i++ {
		s, sok := resp.Score(i)
		t, tok := resp.TokenLength(i)
		fmt.Printf("[%d] text=%q score=%v (ok=%v) tokenLen=%v (ok=%v)\n",
			i, resp.Text(i), s, sok, t, tok)
	}
}
