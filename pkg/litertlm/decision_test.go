package litertlm

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/jupiterrider/ffi"

	"github.com/vladimirvivien/litertlm-go/internal/cstr"
)

func makeStubLazyFun(t *testing.T, orig *lazyFun, addr uintptr) *lazyFun {
	t.Helper()
	var cif ffi.Cif
	if st := ffi.PrepCif(&cif, ffi.DefaultAbi, uint32(len(orig.args)), orig.ret, orig.args...); st != ffi.OK {
		t.Fatalf("PrepCif(%s): %v", orig.name, st)
	}
	lf := &lazyFun{
		name: orig.name,
		ret:  orig.ret,
		args: orig.args,
		fun:  ffi.Fun{Addr: addr, Cif: &cif},
	}
	lf.once.Do(func() {})
	return lf
}

func swapLazyFun(t *testing.T, target **lazyFun, addr uintptr) {
	t.Helper()
	orig := *target
	*target = makeStubLazyFun(t, orig, addr)
	t.Cleanup(func() { *target = orig })
}

func TestDecisionHandles_ZeroSafeAndValidation(t *testing.T) {
	var eng DecisionEngine
	eng.Delete()
	if _, err := NewDecisionEngine(0); err == nil {
		t.Error("expected error on zero settings NewDecisionEngine")
	}
	if _, err := Engine(0).NewDecisionEngine(); err == nil {
		t.Error("expected error on zero Engine NewDecisionEngine")
	}
	if _, err := eng.Decide([]InputData{1}, 1); err == nil {
		t.Error("expected error on zero engine Decide")
	}
	if _, err := DecisionEngine(1).Decide([]InputData{1}, 0); err == nil {
		t.Error("expected error on zero req Decide")
	}
	if _, err := DecisionEngine(1).Decide(nil, 1); err == nil {
		t.Error("expected error on empty inputs Decide")
	}

	var q DecisionQuestion
	q.Delete()
	if err := q.SetTrueDescription("yes"); err == nil {
		t.Error("expected error on zero question SetTrueDescription")
	}
	if err := q.SetFalseDescription("no"); err == nil {
		t.Error("expected error on zero question SetFalseDescription")
	}
	if err := q.AddOption(1); err == nil {
		t.Error("expected error on zero question AddOption")
	}
	if err := DecisionQuestion(1).AddOption(0); err == nil {
		t.Error("expected error on zero option AddOption")
	}
	if err := q.AddLevel("low"); err == nil {
		t.Error("expected error on zero question AddLevel")
	}

	var opt DecisionOption
	opt.Delete()
	if err := opt.SetDescription("desc"); err == nil {
		t.Error("expected error on zero option SetDescription")
	}

	var req DecisionRequest
	req.Delete()
	if err := req.SetTemperature(1.0); err == nil {
		t.Error("expected error on zero request SetTemperature")
	}
	for _, bad := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if err := DecisionRequest(1).SetTemperature(bad); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("SetTemperature(%v) err = %v, want ErrInvalidArgument", bad, err)
		}
	}
	if err := req.AddQuestion(1); err == nil {
		t.Error("expected error on zero request AddQuestion")
	}
	if err := DecisionRequest(1).AddQuestion(0); err == nil {
		t.Error("expected error on zero question AddQuestion")
	}

	var resp DecisionResponse
	resp.Delete()
	if _, err := resp.NumAnswers(); err == nil {
		t.Error("expected error on zero resp NumAnswers")
	}
	if _, err := resp.AnswerIDAt(0); err == nil {
		t.Error("expected error on zero resp AnswerIDAt")
	}
	if _, err := DecisionResponse(1).AnswerIDAt(-1); err == nil {
		t.Error("expected error on negative index AnswerIDAt")
	}
	if _, err := resp.AnswerTypeAt(0); err == nil {
		t.Error("expected error on zero resp AnswerTypeAt")
	}
	if _, err := DecisionResponse(1).AnswerTypeAt(-1); err == nil {
		t.Error("expected error on negative index AnswerTypeAt")
	}
	if _, err := resp.ConfidenceAt(0); err == nil {
		t.Error("expected error on zero resp ConfidenceAt")
	}
	if _, err := DecisionResponse(1).ConfidenceAt(-1); err == nil {
		t.Error("expected error on negative index ConfidenceAt")
	}
	if _, err := resp.NoulAt(0); err == nil {
		t.Error("expected error on zero resp NoulAt")
	}
	if _, err := DecisionResponse(1).NoulAt(-1); err == nil {
		t.Error("expected error on negative index NoulAt")
	}
	if _, err := resp.NoulValueAt(0); err == nil {
		t.Error("expected error on zero resp NoulValueAt")
	}
	if _, err := DecisionResponse(1).NoulValueAt(-1); err == nil {
		t.Error("expected error on negative index NoulValueAt")
	}
	if _, err := resp.ChoiceAt(0); err == nil {
		t.Error("expected error on zero resp ChoiceAt")
	}
	if _, err := DecisionResponse(1).ChoiceAt(-1); err == nil {
		t.Error("expected error on negative index ChoiceAt")
	}
	if _, err := resp.ScoreAt(0); err == nil {
		t.Error("expected error on zero resp ScoreAt")
	}
	if _, err := DecisionResponse(1).ScoreAt(-1); err == nil {
		t.Error("expected error on negative index ScoreAt")
	}
	if _, err := resp.MostLikelyLevelAt(0); err == nil {
		t.Error("expected error on zero resp MostLikelyLevelAt")
	}
	if _, err := DecisionResponse(1).MostLikelyLevelAt(-1); err == nil {
		t.Error("expected error on negative index MostLikelyLevelAt")
	}
	if _, err := resp.NumProbabilitiesAt(0); err == nil {
		t.Error("expected error on zero resp NumProbabilitiesAt")
	}
	if _, err := DecisionResponse(1).NumProbabilitiesAt(-1); err == nil {
		t.Error("expected error on negative index NumProbabilitiesAt")
	}
	if _, err := resp.ProbabilitiesAt(0); err == nil {
		t.Error("expected error on zero resp ProbabilitiesAt")
	}
	if _, err := DecisionResponse(1).ProbabilitiesAt(-1); err == nil {
		t.Error("expected error on negative index ProbabilitiesAt")
	}
	if _, err := resp.OptionIDsAt(0); err == nil {
		t.Error("expected error on zero resp OptionIDsAt")
	}
	if _, err := DecisionResponse(1).OptionIDsAt(-1); err == nil {
		t.Error("expected error on negative index OptionIDsAt")
	}
	if _, err := resp.Answers(); err == nil {
		t.Error("expected error on zero resp Answers")
	}
}

func TestDecision_VersionGating(t *testing.T) {
	withStubAPIVersion(t, 1, 1, 0)

	assertUnimpl := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, ErrUnimplemented) {
			t.Errorf("%s err = %v, want ErrUnimplemented", name, err)
		}
		if _, ok := errors.AsType[*CError](err); !ok {
			t.Errorf("%s err type = %T, want *CError", name, err)
		}
	}

	_, err := NewDecisionEngine(1)
	assertUnimpl("NewDecisionEngine", err)
	_, err = Engine(1).NewDecisionEngine()
	assertUnimpl("Engine.NewDecisionEngine", err)
	_, err = NewNoulQuestionHandle("q", "instr")
	assertUnimpl("NewNoulQuestionHandle", err)
	_, err = NewChoiceQuestionHandle("q", "instr")
	assertUnimpl("NewChoiceQuestionHandle", err)
	_, err = NewScoreQuestionHandle("q", "instr")
	assertUnimpl("NewScoreQuestionHandle", err)
	_, err = NewDecisionOptionHandle("opt")
	assertUnimpl("NewDecisionOptionHandle", err)
	_, err = NewDecisionRequestHandle()
	assertUnimpl("NewDecisionRequestHandle", err)
}

func TestDecisionClient_AndClientDecideValidation(t *testing.T) {
	ctx := context.Background()
	t.Setenv(envModel, "")

	if _, err := NewDecisionClient(ctx); err == nil {
		t.Error("expected error when model path is unset")
	}
	if _, err := NewDecisionClient(ctx, WithConfigFile("missing_decision.json", "")); err == nil {
		t.Error("expected config error propagation in NewDecisionClient")
	}
	if _, err := NewDecisionClient(ctx, WithModel("m.litertlm"), WithMaxQueueDepth(-1)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("NewDecisionClient(WithMaxQueueDepth(-1)) err = %v, want ErrInvalidArgument", err)
	}
	if _, err := NewDecisionClient(ctx, WithModel("m.litertlm"), WithDebuggerEnabled(true)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("NewDecisionClient(WithDebuggerEnabled(true)) err = %v, want ErrInvalidArgument", err)
	}
	if _, err := NewDecisionClient(ctx, WithModel("m.litertlm"), WithMinVisionTokensPerImage(0)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("NewDecisionClient(WithMinVisionTokensPerImage) err = %v, want ErrInvalidArgument", err)
	}

	var nilClient *Client
	q := []DecisionQuestionSpec{NewNoulQuestion("q1", "is true?")}
	if _, err := nilClient.Decide(ctx, "hello", q); err == nil {
		t.Error("expected error on nil Client.Decide")
	}
	closedClient := &Client{closed: true}
	if _, err := closedClient.DecideMulti(ctx, nil, q); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("empty inputs Client.DecideMulti err = %v, want ErrInvalidArgument", err)
	}
	if _, err := closedClient.Decide(ctx, "hello", nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("empty questions Client.Decide err = %v, want ErrInvalidArgument", err)
	}
	if _, err := closedClient.Decide(ctx, "hello", q); err == nil {
		t.Error("expected error on closed Client.Decide")
	}

	var nilDC *DecisionClient
	if err := nilDC.Close(); err != nil {
		t.Errorf("nil DecisionClient.Close err = %v", err)
	}
	if nilDC.Engine() != 0 || nilDC.Settings() != 0 {
		t.Error("expected zero handles from nil DecisionClient")
	}
	if _, err := nilDC.Capabilities(); err == nil {
		t.Error("expected error on nil DecisionClient.Capabilities")
	}
	if _, err := nilDC.Decide(ctx, "hello", q); err == nil {
		t.Error("expected error on nil DecisionClient.Decide")
	}

	closedDC := &DecisionClient{closed: true}
	if err := closedDC.Close(); err != nil {
		t.Errorf("closed DecisionClient.Close err = %v", err)
	}
	if _, err := closedDC.DecideMulti(ctx, nil, q); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("empty inputs DecisionClient.DecideMulti err = %v, want ErrInvalidArgument", err)
	}
	if _, err := closedDC.Decide(ctx, "hello", nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("empty questions DecisionClient.Decide err = %v, want ErrInvalidArgument", err)
	}
	if _, err := closedDC.Decide(ctx, "hello", q); err == nil {
		t.Error("expected error on closed DecisionClient.Decide")
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := closedClient.Decide(canceled, "hi", q); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled Client.Decide err = %v, want context.Canceled", err)
	}
	if _, err := closedDC.Decide(canceled, "hi", q); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled DecisionClient.Decide err = %v, want context.Canceled", err)
	}

	if _, err := runDecision(1, []string{"hi"}, []DecisionQuestionSpec{{ID: "bad", Type: DecisionAnswerType(99), Instructions: "x"}}, nil); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("unknown question type err = %v, want ErrInvalidArgument", err)
	}
	if _, err := runDecision(1, []string{"hi"}, q, []DecisionOptionFunc{WithDecisionTemperature(0)}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("invalid temperature err = %v, want ErrInvalidArgument", err)
	}
}

func TestDecisionClient_CapabilitiesReturnsCachedClone(t *testing.T) {
	dc := &DecisionClient{
		cfg: clientConfig{modelPath: "virtual-decision.litertlm"},
		caps: &ModelCapabilities{
			Path:                "virtual-decision.litertlm",
			ModelType:           ModelTypeLLM,
			SupportedModalities: []Modality{ModalityText},
			ModalityBackends: map[Modality][]BackendType{
				ModalityText: {BackendTypeCPU},
			},
		},
	}
	got1, err := dc.Capabilities()
	if err != nil {
		t.Fatalf("Capabilities 1: %v", err)
	}
	got1.SupportedModalities[0] = ModalityVision
	got1.ModalityBackends[ModalityText][0] = BackendTypeGPU

	got2, err := dc.Capabilities()
	if err != nil {
		t.Fatalf("Capabilities 2: %v", err)
	}
	if got2.SupportedModalities[0] != ModalityText || got2.ModalityBackends[ModalityText][0] != BackendTypeCPU {
		t.Errorf("cached DecisionClient caps mutated: %+v", got2)
	}
}

func TestDecision_All32SymbolsStubLifecycleAndCopySafety(t *testing.T) {
	withStubAPIVersion(t, 1, 2, 0)

	type fakeAnswer struct {
		id         []byte
		typ        DecisionAnswerType
		confidence float32
		noul       float32
		noulValue  uint8
		choice     []byte
		score      float32
		level      uint64
		probs      []float32
		optIDs     [][]byte
		optIDPtrs  []*byte
	}
	makeCStr := func(s string) []byte {
		b := make([]byte, len(s)+1)
		copy(b, s)
		return b
	}
	makeFakeAnswers := func() []fakeAnswer {
		optA := makeCStr("billing")
		optB := makeCStr("support")
		return []fakeAnswer{
			{
				id:         makeCStr("urgent"),
				typ:        DecisionAnswerNoul,
				confidence: 0.9,
				noul:       0.9,
				noulValue:  1,
			},
			{
				id:         makeCStr("team"),
				typ:        DecisionAnswerChoice,
				confidence: 0.8,
				choice:     makeCStr("billing"),
				probs:      []float32{0.8, 0.2},
				optIDs:     [][]byte{optA, optB},
				optIDPtrs:  []*byte{&optA[0], &optB[0]},
			},
			{
				id:         makeCStr("severity"),
				typ:        DecisionAnswerScore,
				confidence: 0.7,
				score:      1.6,
				level:      2,
				probs:      []float32{0.1, 0.2, 0.7},
			},
			{
				id:         makeCStr("future_kind"),
				typ:        DecisionAnswerType(99),
				confidence: 0.42,
			},
		}
	}

	var (
		mu             sync.Mutex
		nextHandle     uintptr = 1000
		createdFromEng bool
		deletedEngs    []uintptr
		gotTemp        float32
		gotTrueDesc    string
		gotFalseDesc   string
		gotOptDescs    []string
		gotLevels      []string
		gotQuestions   int
		gotNumInputs   uint64
		activeResp     uintptr
		answers        = makeFakeAnswers()
	)
	alloc := func() uintptr {
		mu.Lock()
		defer mu.Unlock()
		nextHandle++
		return nextHandle
	}
	getAns := func(idx uint64) (*fakeAnswer, StatusCode) {
		if int(idx) >= len(answers) {
			return nil, StatusOutOfRange
		}
		return &answers[idx], StatusOk
	}

	// Engine (4 symbols).
	swapLazyFun(t, &experimentalDecisionEngineCreateFunc, purego.NewCallback(func(_ uintptr, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionEngineCreateFromEngineFunc, purego.NewCallback(func(_ uintptr, out *uintptr) uintptr {
		mu.Lock()
		createdFromEng = true
		mu.Unlock()
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionEngineDeleteFunc, purego.NewCallback(func(h uintptr) uintptr {
		mu.Lock()
		deletedEngs = append(deletedEngs, h)
		mu.Unlock()
		return 0
	}))
	swapLazyFun(t, &experimentalDecisionEngineDecideFunc, purego.NewCallback(func(_ uintptr, _ uintptr, numInputs uint64, _ uintptr, out *uintptr) uintptr {
		mu.Lock()
		gotNumInputs = numInputs
		answers = makeFakeAnswers()
		nextHandle++
		activeResp = nextHandle
		*out = activeResp
		mu.Unlock()
		return uintptr(StatusOk)
	}))

	// InputData (2 symbols) so runDecision works end-to-end without native lib.
	swapLazyFun(t, &inputDataCreateFunc, purego.NewCallback(func(_ int32, _ uintptr, _ uint64, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &inputDataDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		return 0
	}))

	// Question (8 symbols).
	swapLazyFun(t, &experimentalDecisionQuestionCreateNoulFunc, purego.NewCallback(func(_, _ *byte, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionCreateChoiceFunc, purego.NewCallback(func(_, _ *byte, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionCreateScoreFunc, purego.NewCallback(func(_, _ *byte, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		return 0
	}))
	swapLazyFun(t, &experimentalDecisionQuestionSetTrueDescriptionFunc, purego.NewCallback(func(_ uintptr, desc *byte) uintptr {
		mu.Lock()
		gotTrueDesc = cstr.BytePtrToString(desc)
		mu.Unlock()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionSetFalseDescriptionFunc, purego.NewCallback(func(_ uintptr, desc *byte) uintptr {
		mu.Lock()
		gotFalseDesc = cstr.BytePtrToString(desc)
		mu.Unlock()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionAddOptionFunc, purego.NewCallback(func(_, _ uintptr) uintptr {
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionAddLevelFunc, purego.NewCallback(func(_ uintptr, desc *byte) uintptr {
		mu.Lock()
		gotLevels = append(gotLevels, cstr.BytePtrToString(desc))
		mu.Unlock()
		return uintptr(StatusOk)
	}))

	// Option (3 symbols).
	swapLazyFun(t, &experimentalDecisionOptionCreateFunc, purego.NewCallback(func(_ *byte, out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionOptionDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		return 0
	}))
	swapLazyFun(t, &experimentalDecisionOptionSetDescriptionFunc, purego.NewCallback(func(_ uintptr, desc *byte) uintptr {
		mu.Lock()
		gotOptDescs = append(gotOptDescs, cstr.BytePtrToString(desc))
		mu.Unlock()
		return uintptr(StatusOk)
	}))

	// Request (4 symbols).
	swapLazyFun(t, &experimentalDecisionRequestCreateFunc, purego.NewCallback(func(out *uintptr) uintptr {
		*out = alloc()
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionRequestDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		return 0
	}))
	// Pin the production binding's real C float signature, then stub with uint32
	// IEEE-754 bits because Windows syscall.compileCallback rejects float args.
	{
		origTemp := experimentalDecisionRequestSetTemperatureFunc
		if len(origTemp.args) != 2 || origTemp.args[1] != &ffi.TypeFloat {
			t.Fatalf("SetTemperature args = %v, want [ptr, float]", origTemp.args)
		}
		tempArgs := []*ffi.Type{&ffi.TypePointer, &ffi.TypeUint32}
		var tempCif ffi.Cif
		if st := ffi.PrepCif(&tempCif, ffi.DefaultAbi, uint32(len(tempArgs)), origTemp.ret, tempArgs...); st != ffi.OK {
			t.Fatalf("PrepCif(%s): %v", origTemp.name, st)
		}
		tempCB := purego.NewCallback(func(_ uintptr, tempBits uint32) uintptr {
			mu.Lock()
			gotTemp = math.Float32frombits(tempBits)
			mu.Unlock()
			return uintptr(StatusOk)
		})
		lf := &lazyFun{
			name: origTemp.name,
			ret:  origTemp.ret,
			args: tempArgs,
			fun:  ffi.Fun{Addr: tempCB, Cif: &tempCif},
		}
		lf.once.Do(func() {})
		experimentalDecisionRequestSetTemperatureFunc = lf
		t.Cleanup(func() { experimentalDecisionRequestSetTemperatureFunc = origTemp })
	}
	swapLazyFun(t, &experimentalDecisionRequestAddQuestionFunc, purego.NewCallback(func(_, _ uintptr) uintptr {
		mu.Lock()
		gotQuestions++
		mu.Unlock()
		return uintptr(StatusOk)
	}))

	// Response (13 symbols).
	swapLazyFun(t, &experimentalDecisionResponseDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		mu.Lock()
		// Corrupt backing fake C buffers on delete to prove Go copied everything.
		for i := range answers {
			for j := 0; j < len(answers[i].id)-1; j++ {
				answers[i].id[j] = 'X'
			}
			for j := 0; j < len(answers[i].choice)-1; j++ {
				answers[i].choice[j] = 'X'
			}
			for j := range answers[i].probs {
				answers[i].probs[j] = -1
			}
			for _, b := range answers[i].optIDs {
				for j := 0; j < len(b)-1; j++ {
					b[j] = 'Z'
				}
			}
		}
		mu.Unlock()
		return 0
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetNumAnswersFunc, purego.NewCallback(func(_ uintptr, out *uint64) uintptr {
		*out = uint64(len(answers))
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetAnswerIDAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out **byte) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		*out = &a.id[0]
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetAnswerTypeAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *int32) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		*out = int32(a.typ)
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetConfidenceAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *float32) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		*out = a.confidence
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetNoulAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *float32) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerNoul {
			return uintptr(StatusNotFound)
		}
		*out = a.noul
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetNoulValueAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *uint8) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerNoul {
			return uintptr(StatusNotFound)
		}
		*out = a.noulValue
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetChoiceAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out **byte) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerChoice {
			return uintptr(StatusNotFound)
		}
		*out = &a.choice[0]
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetScoreAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *float32) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerScore {
			return uintptr(StatusNotFound)
		}
		*out = a.score
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetMostLikelyLevelAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *uint64) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerScore {
			return uintptr(StatusNotFound)
		}
		*out = a.level
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetNumProbabilitiesAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out *uint64) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerChoice && a.typ != DecisionAnswerScore {
			return uintptr(StatusNotFound)
		}
		*out = uint64(len(a.probs))
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetProbabilitiesAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out **float32) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerChoice && a.typ != DecisionAnswerScore {
			return uintptr(StatusNotFound)
		}
		*out = &a.probs[0]
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseGetOptionIDsAtFunc, purego.NewCallback(func(_ uintptr, idx uint64, out ***byte) uintptr {
		a, st := getAns(idx)
		if st != StatusOk {
			return uintptr(st)
		}
		if a.typ != DecisionAnswerChoice {
			return uintptr(StatusNotFound)
		}
		*out = &a.optIDPtrs[0]
		return uintptr(StatusOk)
	}))

	// 1. Exercise standalone NewDecisionEngine.
	standalone, err := NewDecisionEngine(EngineSettings(1))
	if err != nil {
		t.Fatalf("NewDecisionEngine: %v", err)
	}
	standalone.Delete()

	// 2. Exercise shared Client.DecideMulti end-to-end across all 32 symbols.
	c := &Client{engine: Engine(77)}
	questions := []DecisionQuestionSpec{
		NewNoulQuestion("urgent", "Is this urgent?", WithTrueDescription("needs action"), WithFalseDescription("can wait")),
		NewChoiceQuestion("team", "Route ticket", DecisionChoiceOption{ID: "billing", Description: "invoices"}, DecisionChoiceOption{ID: "support", Description: "bugs"}),
		NewScoreQuestion("severity", "Rate severity", "low", "medium", "high"),
	}
	got, err := c.DecideMulti(context.Background(), []string{"line 1", "line 2"}, questions, WithDecisionTemperature(0.75))
	if err != nil {
		t.Fatalf("Client.DecideMulti: %v", err)
	}

	if !createdFromEng {
		t.Error("expected Engine.NewDecisionEngine to be called lazily")
	}
	if gotNumInputs != 2 || gotQuestions != 3 {
		t.Errorf("gotNumInputs=%d gotQuestions=%d, want 2 and 3", gotNumInputs, gotQuestions)
	}
	if gotTemp != 0.75 {
		t.Errorf("gotTemp = %v, want 0.75", gotTemp)
	}
	if gotTrueDesc != "needs action" || gotFalseDesc != "can wait" {
		t.Errorf("noul descriptions = (%q, %q)", gotTrueDesc, gotFalseDesc)
	}
	if !slices.Equal(gotOptDescs, []string{"invoices", "bugs"}) {
		t.Errorf("option descriptions = %v", gotOptDescs)
	}
	if !slices.Equal(gotLevels, []string{"low", "medium", "high"}) {
		t.Errorf("levels = %v", gotLevels)
	}

	// Verify copied values survived response deletion mutation.
	if len(got) != 4 {
		t.Fatalf("len(got) = %d, want 4", len(got))
	}
	if got[0].ID != "urgent" || got[0].Type != DecisionAnswerNoul || got[0].Noul != 0.9 || !got[0].NoulValue {
		t.Errorf("answer 0 = %+v", got[0])
	}
	if got[1].ID != "team" || got[1].Type != DecisionAnswerChoice || got[1].Choice != "billing" ||
		!slices.Equal(got[1].Probabilities, []float32{0.8, 0.2}) ||
		!slices.Equal(got[1].OptionIDs, []string{"billing", "support"}) {
		t.Errorf("answer 1 = %+v", got[1])
	}
	if got[2].ID != "severity" || got[2].Type != DecisionAnswerScore || got[2].Score != 1.6 ||
		got[2].MostLikelyLevel != 2 || !slices.Equal(got[2].Probabilities, []float32{0.1, 0.2, 0.7}) {
		t.Errorf("answer 2 = %+v", got[2])
	}
	if got[3].ID != "future_kind" || got[3].Type != DecisionAnswerType(99) || got[3].Confidence != 0.42 {
		t.Errorf("answer 3 (unknown type) = %+v", got[3])
	}

	// 3. Verify ErrNotFound on mismatched answer types and ErrOutOfRange on bad index.
	resp := DecisionResponse(activeResp)
	answers = makeFakeAnswers()
	if _, err := resp.OptionIDsAt(2); !errors.Is(err, ErrNotFound) {
		t.Errorf("OptionIDsAt(score) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.ProbabilitiesAt(0); !errors.Is(err, ErrNotFound) {
		t.Errorf("ProbabilitiesAt(noul) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.ChoiceAt(2); !errors.Is(err, ErrNotFound) {
		t.Errorf("ChoiceAt(score) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.NoulAt(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("NoulAt(choice) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.ScoreAt(0); !errors.Is(err, ErrNotFound) {
		t.Errorf("ScoreAt(noul) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.MostLikelyLevelAt(1); !errors.Is(err, ErrNotFound) {
		t.Errorf("MostLikelyLevelAt(choice) err = %v, want ErrNotFound", err)
	}
	if _, err := resp.AnswerIDAt(99); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("AnswerIDAt(99) err = %v, want ErrOutOfRange", err)
	}
	if len(deletedEngs) != 1 || deletedEngs[0] != uintptr(standalone) {
		t.Errorf("deletedEngs = %v, want [%v]", deletedEngs, standalone)
	}
}

func TestDecision_BoundedGateReturnsErrBusy(t *testing.T) {
	withStubAPIVersion(t, 1, 2, 0)
	entered := make(chan struct{})
	release := make(chan struct{})
	swapLazyFun(t, &inputDataCreateFunc, purego.NewCallback(func(_ int32, _ uintptr, _ uint64, out *uintptr) uintptr {
		*out = 1
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &inputDataDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr { return 0 }))
	swapLazyFun(t, &experimentalDecisionRequestCreateFunc, purego.NewCallback(func(out *uintptr) uintptr {
		*out = 1
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionRequestDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr { return 0 }))
	swapLazyFun(t, &experimentalDecisionQuestionCreateNoulFunc, purego.NewCallback(func(_, _ *byte, out *uintptr) uintptr {
		*out = 1
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionQuestionDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr { return 0 }))
	swapLazyFun(t, &experimentalDecisionRequestAddQuestionFunc, purego.NewCallback(func(_, _ uintptr) uintptr {
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionResponseDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr { return 0 }))
	swapLazyFun(t, &experimentalDecisionResponseGetNumAnswersFunc, purego.NewCallback(func(_ uintptr, out *uint64) uintptr {
		*out = 0
		return uintptr(StatusOk)
	}))
	swapLazyFun(t, &experimentalDecisionEngineDecideFunc, purego.NewCallback(func(_, _ uintptr, _ uint64, _ uintptr, out *uintptr) uintptr {
		close(entered)
		<-release
		*out = 1
		return uintptr(StatusOk)
	}))

	zero := 0
	q := []DecisionQuestionSpec{NewNoulQuestion("q1", "ok?")}

	// Shared Client.
	c := &Client{engine: 1, decisionEngine: 2, gate: newBoundedGate(&zero)}
	done := make(chan error, 1)
	go func() {
		_, err := c.Decide(context.Background(), "hi", q)
		done <- err
	}()
	<-entered
	if _, err := c.Decide(context.Background(), "hi", q); !errors.Is(err, ErrBusy) {
		t.Errorf("concurrent Client.Decide err = %v, want ErrBusy", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Errorf("first Client.Decide err = %v", err)
	}

	// Standalone DecisionClient.
	entered = make(chan struct{})
	release = make(chan struct{})
	dc := &DecisionClient{engine: 2, gate: newBoundedGate(&zero)}
	go func() {
		_, err := dc.Decide(context.Background(), "hi", q)
		done <- err
	}()
	<-entered
	if _, err := dc.Decide(context.Background(), "hi", q); !errors.Is(err, ErrBusy) {
		t.Errorf("concurrent DecisionClient.Decide err = %v, want ErrBusy", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Errorf("first DecisionClient.Decide err = %v", err)
	}
}

func TestClientClose_DeletesDecisionEngineBeforeEngine(t *testing.T) {
	var (
		mu    sync.Mutex
		order []string
	)
	swapLazyFun(t, &experimentalDecisionEngineDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		mu.Lock()
		order = append(order, "decision")
		mu.Unlock()
		return 0
	}))
	swapLazyFun(t, &engineDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		mu.Lock()
		order = append(order, "engine")
		mu.Unlock()
		return 0
	}))
	swapLazyFun(t, &engineSettingsDeleteFunc, purego.NewCallback(func(_ uintptr) uintptr {
		mu.Lock()
		order = append(order, "settings")
		mu.Unlock()
		return 0
	}))

	// Sequential check.
	c := &Client{engine: 11, settings: 12, decisionEngine: 13}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := strings.Join(order, ","); got != "decision,engine,settings" {
		t.Errorf("close order = %q, want decision,engine,settings", got)
	}

	// Concurrent race check.
	var seq atomic.Int32
	for range 20 {
		mu.Lock()
		order = nil
		mu.Unlock()
		seq.Add(1)
		rc := &Client{engine: 21, settings: 22, decisionEngine: 23}
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				_ = rc.Close()
				_ = rc.Engine()
				_ = rc.Settings()
			})
		}
		wg.Wait()
		if got := strings.Join(order, ","); got != "decision,engine,settings" {
			t.Fatalf("concurrent close order = %q, want decision,engine,settings", got)
		}
	}
}
