// decision evaluates boolean (noul), choice, and score questions over shared
// text input using the experimental LiteRT-LM DecisionEngine C API (1.2.0+).
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	model := flag.String("model", "", "path to a .litertlm LLM model file (falls back to LITERTLM_MODEL env)")
	getModel := flag.String("get-model", "", "download model from Hugging Face or URL if set")
	libPath := flag.String("lib", os.Getenv("LITERTLM_LIB"), "directory holding LiteRT-LM shared libs (falls back to LITERTLM_LIB env)")
	getLib := flag.String("get-lib", "", "download LiteRT-LM shared library version if set (e.g. v0.21.0)")
	backend := flag.String("backend", "cpu", "inference backend (cpu | gpu | npu)")
	shared := flag.Bool("shared", false, "share an Engine via Client.Decide instead of creating a standalone DecisionClient")
	temp := flag.Float64("temp", 0, "optional softmax temperature (> 0); 0 uses the engine default")
	text := flag.String("text", "Alert: primary database cluster is unreachable and checkout API is returning HTTP 503.", "shared text input to classify")
	extraText := flag.String("extra-text", "", "optional second text segment (calls DecideMulti when set)")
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

	questions := []litertlm.DecisionQuestionSpec{
		litertlm.NewNoulQuestion(
			"is_urgent",
			"Does this message report an urgent production outage?",
			litertlm.WithTrueDescription("Active outage or critical failure requiring immediate action."),
			litertlm.WithFalseDescription("Routine inquiry or low-priority task."),
		),
		litertlm.NewChoiceQuestion(
			"department",
			"Which team should handle this message?",
			litertlm.DecisionChoiceOption{ID: "billing", Description: "Invoices, refunds, and payment charges"},
			litertlm.DecisionChoiceOption{ID: "infrastructure", Description: "Servers, outages, and database availability"},
			litertlm.DecisionChoiceOption{ID: "sales", Description: "Pricing, quotes, and product demos"},
		),
		litertlm.NewScoreQuestion(
			"severity",
			"Rate the operational severity of this message.",
			"Informational or no impact",
			"Minor inconvenience",
			"Degraded service affecting some users",
			"Critical outage affecting production",
		),
	}

	var callOpts []litertlm.DecisionOptionFunc
	if *temp > 0 {
		callOpts = append(callOpts, litertlm.WithDecisionTemperature(float32(*temp)))
	}

	litertlm.SetMinLogLevel(litertlm.LogQuiet)
	clientOpts := []litertlm.Option{
		litertlm.WithLib(resolvedLib),
		litertlm.WithModel(resolvedModel),
		litertlm.WithBackend(*backend),
	}

	var (
		answers []litertlm.DecisionAnswer
		err     error
	)
	if *shared {
		client, newErr := litertlm.New(ctx, clientOpts...)
		if newErr != nil {
			fmt.Fprintf(os.Stderr, "new client: %v\n", newErr)
			os.Exit(1)
		}
		defer func() { _ = client.Close() }()
		if *extraText != "" {
			answers, err = client.DecideMulti(ctx, []string{*text, *extraText}, questions, callOpts...)
		} else {
			answers, err = client.Decide(ctx, *text, questions, callOpts...)
		}
	} else {
		dc, newErr := litertlm.NewDecisionClient(ctx, clientOpts...)
		if newErr != nil {
			fmt.Fprintf(os.Stderr, "new decision client: %v\n", newErr)
			os.Exit(1)
		}
		defer func() { _ = dc.Close() }()
		if *extraText != "" {
			answers, err = dc.DecideMulti(ctx, []string{*text, *extraText}, questions, callOpts...)
		} else {
			answers, err = dc.Decide(ctx, *text, questions, callOpts...)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "decide: %v\n", err)
		os.Exit(1)
	}

	printAnswers(answers)
}

func printAnswers(answers []litertlm.DecisionAnswer) {
	for _, a := range answers {
		switch a.Type {
		case litertlm.DecisionAnswerNoul:
			fmt.Printf("%s [noul]: value=%v prob=%.4f confidence=%.4f\n", a.ID, a.NoulValue, a.Noul, a.Confidence)
		case litertlm.DecisionAnswerChoice:
			fmt.Printf("%s [choice]: choice=%s confidence=%.4f\n", a.ID, a.Choice, a.Confidence)
			for i, id := range a.OptionIDs {
				var p float32
				if i < len(a.Probabilities) {
					p = a.Probabilities[i]
				}
				fmt.Printf("  - %s: %.4f\n", id, p)
			}
		case litertlm.DecisionAnswerScore:
			fmt.Printf("%s [score]: score=%.4f most_likely_level=%d confidence=%.4f probs=%v\n",
				a.ID, a.Score, a.MostLikelyLevel, a.Confidence, a.Probabilities)
		default:
			fmt.Printf("%s [%s]: confidence=%.4f\n", a.ID, a.Type, a.Confidence)
		}
	}
}
