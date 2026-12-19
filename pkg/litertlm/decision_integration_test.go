package litertlm_test

import (
	"context"
	"errors"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func TestLive_V093_DecisionEngine(t *testing.T) {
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
		if _, reqErr := litertlm.NewDecisionRequestHandle(); !errors.Is(reqErr, litertlm.ErrUnimplemented) {
			t.Errorf("NewDecisionRequestHandle on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, reqErr)
		}
		if _, qErr := litertlm.NewNoulQuestionHandle("q1", "is ok?"); !errors.Is(qErr, litertlm.ErrUnimplemented) {
			t.Errorf("NewNoulQuestionHandle on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, qErr)
		}
		c, cErr := litertlm.New(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend(backend),
		)
		if cErr != nil {
			t.Fatalf("New: %v", cErr)
		}
		defer func() { _ = c.Close() }()
		if _, deErr := c.Engine().NewDecisionEngine(); !errors.Is(deErr, litertlm.ErrUnimplemented) {
			t.Errorf("Engine.NewDecisionEngine on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, deErr)
		}
		if _, dcErr := litertlm.NewDecisionClient(ctx,
			litertlm.WithLib(libDir),
			litertlm.WithModel(modelPath),
			litertlm.WithBackend(backend),
		); !errors.Is(dcErr, litertlm.ErrUnimplemented) {
			t.Errorf("NewDecisionClient on %d.%d.%d err = %v, want ErrUnimplemented", maj, minVer, pat, dcErr)
		}
		return
	}

	questions := []litertlm.DecisionQuestionSpec{
		litertlm.NewNoulQuestion(
			"is_urgent",
			"Does this message report an urgent production outage?",
			litertlm.WithTrueDescription("Active outage or critical failure requiring immediate action."),
			litertlm.WithFalseDescription("Routine question or low-priority request."),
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

	assertAnswers := func(t *testing.T, answers []litertlm.DecisionAnswer) {
		t.Helper()
		if len(answers) != 3 {
			t.Fatalf("len(answers) = %d, want 3", len(answers))
		}
		for i, a := range answers {
			if a.Confidence < 0 || a.Confidence > 1 || math.IsNaN(float64(a.Confidence)) {
				t.Errorf("answer[%d] (%s) confidence = %v out of [0, 1]", i, a.ID, a.Confidence)
			}
		}

		// noul
		noul := answers[0]
		if noul.ID != "is_urgent" || noul.Type != litertlm.DecisionAnswerNoul {
			t.Fatalf("answer[0] = %+v, want is_urgent/Noul", noul)
		}
		if noul.Noul < 0 || noul.Noul > 1 || math.IsNaN(float64(noul.Noul)) {
			t.Errorf("noul = %v out of [0, 1]", noul.Noul)
		}
		if noul.NoulValue != (noul.Noul >= 0.5) {
			t.Errorf("noulValue = %v does not match noul = %v", noul.NoulValue, noul.Noul)
		}

		// choice
		choice := answers[1]
		if choice.ID != "department" || choice.Type != litertlm.DecisionAnswerChoice {
			t.Fatalf("answer[1] = %+v, want department/Choice", choice)
		}
		wantOpts := []string{"billing", "infrastructure", "sales"}
		if !slices.Equal(choice.OptionIDs, wantOpts) {
			t.Errorf("choice.OptionIDs = %v, want %v", choice.OptionIDs, wantOpts)
		}
		if !slices.Contains(wantOpts, choice.Choice) {
			t.Errorf("choice.Choice = %q not in %v", choice.Choice, wantOpts)
		}
		if len(choice.Probabilities) != len(wantOpts) {
			t.Fatalf("len(choice.Probabilities) = %d, want %d", len(choice.Probabilities), len(wantOpts))
		}
		var sumChoice float64
		for _, p := range choice.Probabilities {
			sumChoice += float64(p)
		}
		if math.Abs(sumChoice-1.0) > 1e-3 {
			t.Errorf("choice probabilities sum = %f, want ~1.0 (%v)", sumChoice, choice.Probabilities)
		}

		// score
		score := answers[2]
		if score.ID != "severity" || score.Type != litertlm.DecisionAnswerScore {
			t.Fatalf("answer[2] = %+v, want severity/Score", score)
		}
		if len(score.Probabilities) != 4 {
			t.Fatalf("len(score.Probabilities) = %d, want 4", len(score.Probabilities))
		}
		var sumScore float64
		for _, p := range score.Probabilities {
			sumScore += float64(p)
		}
		if math.Abs(sumScore-1.0) > 1e-3 {
			t.Errorf("score probabilities sum = %f, want ~1.0 (%v)", sumScore, score.Probabilities)
		}
		if score.Score < 0 || score.Score > 3 {
			t.Errorf("score = %v out of [0, 3]", score.Score)
		}
		if score.MostLikelyLevel < 0 || score.MostLikelyLevel >= len(score.Probabilities) {
			t.Fatalf("MostLikelyLevel = %d out of range", score.MostLikelyLevel)
		}
		if math.Abs(float64(score.Probabilities[score.MostLikelyLevel]-score.Confidence)) > 1e-4 {
			t.Errorf("probs[%d]=%v != confidence=%v", score.MostLikelyLevel, score.Probabilities[score.MostLikelyLevel], score.Confidence)
		}

		t.Logf("backend=%s noul=%s:%.3f(%v) choice=%s(conf=%.3f,probs=%v) score=%.3f(level=%d,probs=%v)",
			backend, noul.ID, noul.Noul, noul.NoulValue, choice.Choice, choice.Confidence, choice.Probabilities,
			score.Score, score.MostLikelyLevel, score.Probabilities)
	}

	// 1. Shared-engine Client.Decide interleaved with Client.Generate.
	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend(backend),
	)
	if err != nil {
		t.Fatalf("New(backend=%s): %v", backend, err)
	}
	defer func() { _ = client.Close() }()

	sharedAns, err := client.Decide(ctx,
		"Alert: primary PostgreSQL cluster is unreachable and checkout API is returning 503 errors for all customers.",
		questions,
	)
	if err != nil {
		t.Fatalf("Client.Decide: %v", err)
	}
	assertAnswers(t, sharedAns)

	genText, err := client.Generate(ctx, "Reply with OK.", litertlm.WithMaxOutputTokens(16))
	if err != nil {
		t.Fatalf("Client.Generate interleaved: %v", err)
	}
	if genText == "" {
		t.Fatal("Client.Generate returned empty text")
	}

	multiAns, err := client.DecideMulti(ctx, []string{
		"Customer ticket #401:",
		"I was double-charged on invoice INV-8832 and need a refund.",
	}, questions, litertlm.WithDecisionTemperature(0.8))
	if err != nil {
		t.Fatalf("Client.DecideMulti: %v", err)
	}
	assertAnswers(t, multiAns)

	// Explicit Close before standalone DecisionClient to avoid holding two engines on GPU/RAM.
	if closeErr := client.Close(); closeErr != nil {
		t.Fatalf("client.Close: %v", closeErr)
	}

	// 2. Standalone DecisionClient.
	dc, err := litertlm.NewDecisionClient(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
		litertlm.WithBackend(backend),
	)
	if err != nil {
		t.Fatalf("NewDecisionClient(backend=%s): %v", backend, err)
	}
	defer func() { _ = dc.Close() }()

	if dc.Engine() == 0 || dc.Settings() == 0 {
		t.Errorf("expected nonzero handles: engine=%v settings=%v", dc.Engine(), dc.Settings())
	}
	caps, err := dc.Capabilities()
	if err != nil {
		t.Fatalf("DecisionClient.Capabilities: %v", err)
	}
	if caps.ModelType != litertlm.ModelTypeLLM {
		t.Errorf("caps.ModelType = %v, want LLM", caps.ModelType)
	}

	dcAns, err := dc.Decide(ctx,
		"Alert: primary PostgreSQL cluster is unreachable and checkout API is returning 503 errors.",
		questions,
	)
	if err != nil {
		t.Fatalf("DecisionClient.Decide: %v", err)
	}
	assertAnswers(t, dcAns)
}
