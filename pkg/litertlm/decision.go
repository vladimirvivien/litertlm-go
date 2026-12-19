package litertlm

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"sync"
	"unsafe"

	"github.com/vladimirvivien/litertlm-go/internal/cstr"
)

// All functions and types in this file wrap the experimental Decision Engine
// C API (c/decision_engine.h, LiteRT-LM C API 1.2.0+). The upstream API is
// marked experimental and may change or drop the "experimental_" prefix in
// future runtime releases.

// ---- Low-level DecisionEngine lifecycle ----

// NewDecisionEngine creates a standalone DecisionEngine configured by settings
// (requires LiteRT-LM C API 1.2.0+). The settings are copied; the caller keeps
// ownership and may Delete them after this call returns.
func NewDecisionEngine(settings EngineSettings) (DecisionEngine, error) {
	if settings == 0 {
		return 0, fmt.Errorf("litertlm: experimental_decision_engine_create: invalid engine settings")
	}
	if err := requireAPIVersion(1, 2); err != nil {
		return 0, err
	}
	return callStatusHandle[DecisionEngine](
		experimentalDecisionEngineCreateFunc,
		"experimental_decision_engine_create",
		unsafe.Pointer(&settings),
	)
}

// NewDecisionEngine creates a DecisionEngine sharing e's weights, tokenizer,
// and executor (requires LiteRT-LM C API 1.2.0+). The returned DecisionEngine
// MUST be deleted strictly before e.
//
// When single-threaded execution is enabled on e, calls on the returned
// DecisionEngine must not overlap with calls on e or on any Session or
// Conversation created from e.
func (e Engine) NewDecisionEngine() (DecisionEngine, error) {
	if e == 0 {
		return 0, fmt.Errorf("litertlm: experimental_decision_engine_create_from_engine: invalid engine")
	}
	if err := requireAPIVersion(1, 2); err != nil {
		return 0, err
	}
	return callStatusHandle[DecisionEngine](
		experimentalDecisionEngineCreateFromEngineFunc,
		"experimental_decision_engine_create_from_engine",
		unsafe.Pointer(&e),
	)
}

// Delete releases a DecisionEngine handle. Safe to call on 0.
func (e DecisionEngine) Delete() { deleteHandle(e, experimentalDecisionEngineDeleteFunc) }

// Decide answers the questions in req about the shared text inputs.
// The caller retains ownership of inputs and req, and must Delete the returned
// DecisionResponse.
func (e DecisionEngine) Decide(inputs []InputData, req DecisionRequest) (DecisionResponse, error) {
	if e == 0 {
		return 0, fmt.Errorf("litertlm: experimental_decision_engine_decide: invalid decision engine")
	}
	if req == 0 {
		return 0, fmt.Errorf("litertlm: experimental_decision_engine_decide: invalid decision request")
	}
	if len(inputs) == 0 {
		return 0, fmt.Errorf("litertlm: experimental_decision_engine_decide: no inputs")
	}
	inputsPtr := unsafe.Pointer(&inputs[0])
	n := uint64(len(inputs))
	resp, err := callStatusHandle[DecisionResponse](
		experimentalDecisionEngineDecideFunc,
		"experimental_decision_engine_decide",
		unsafe.Pointer(&e),
		unsafe.Pointer(&inputsPtr),
		unsafe.Pointer(&n),
		unsafe.Pointer(&req),
	)
	runtime.KeepAlive(inputs)
	return resp, err
}

// ---- Low-level DecisionQuestion, DecisionOption, and DecisionRequest ----

func createDecisionQuestion(id, instructions string, f *lazyFun, op string) (DecisionQuestion, error) {
	if err := requireAPIVersion(1, 2); err != nil {
		return 0, err
	}
	idPtr, err := cstr.BytePtrFromString(id)
	if err != nil {
		return 0, err
	}
	instrPtr, err := cstr.BytePtrFromString(instructions)
	if err != nil {
		return 0, err
	}
	q, err := callStatusHandle[DecisionQuestion](f, op, unsafe.Pointer(&idPtr), unsafe.Pointer(&instrPtr))
	runtime.KeepAlive(idPtr)
	runtime.KeepAlive(instrPtr)
	return q, err
}

// NewNoulQuestionHandle creates a boolean (noul) DecisionQuestion handle
// (requires LiteRT-LM C API 1.2.0+). Caller must Delete it.
func NewNoulQuestionHandle(id, instructions string) (DecisionQuestion, error) {
	return createDecisionQuestion(id, instructions,
		experimentalDecisionQuestionCreateNoulFunc,
		"experimental_decision_question_create_noul")
}

// NewChoiceQuestionHandle creates a mutually exclusive choice DecisionQuestion
// handle (requires LiteRT-LM C API 1.2.0+). Caller must Delete it.
func NewChoiceQuestionHandle(id, instructions string) (DecisionQuestion, error) {
	return createDecisionQuestion(id, instructions,
		experimentalDecisionQuestionCreateChoiceFunc,
		"experimental_decision_question_create_choice")
}

// NewScoreQuestionHandle creates an ordered-level score DecisionQuestion
// handle (requires LiteRT-LM C API 1.2.0+). Caller must Delete it.
func NewScoreQuestionHandle(id, instructions string) (DecisionQuestion, error) {
	return createDecisionQuestion(id, instructions,
		experimentalDecisionQuestionCreateScoreFunc,
		"experimental_decision_question_create_score")
}

// Delete releases a DecisionQuestion handle. Safe to call on 0.
func (q DecisionQuestion) Delete() { deleteHandle(q, experimentalDecisionQuestionDeleteFunc) }

// SetTrueDescription sets the optional description of when a noul question is
// true. Passing "" clears the description.
func (q DecisionQuestion) SetTrueDescription(desc string) error {
	return setHandleString(q, "decision question",
		experimentalDecisionQuestionSetTrueDescriptionFunc,
		"experimental_decision_question_set_true_description", desc)
}

// SetFalseDescription sets the optional description of when a noul question is
// false. Passing "" clears the description.
func (q DecisionQuestion) SetFalseDescription(desc string) error {
	return setHandleString(q, "decision question",
		experimentalDecisionQuestionSetFalseDescriptionFunc,
		"experimental_decision_question_set_false_description", desc)
}

// AddOption appends a copy of opt to a choice DecisionQuestion. The caller
// retains ownership of opt and may Delete or reuse it after this call returns.
func (q DecisionQuestion) AddOption(opt DecisionOption) error {
	if opt == 0 {
		return fmt.Errorf("litertlm: experimental_decision_question_add_option: invalid decision option")
	}
	return setHandleConfig(q, "decision question",
		experimentalDecisionQuestionAddOptionFunc,
		"experimental_decision_question_add_option", opt)
}

// AddLevel appends a level description to a score DecisionQuestion, ordered
// from lowest level (0) to highest.
func (q DecisionQuestion) AddLevel(desc string) error {
	return setHandleString(q, "decision question",
		experimentalDecisionQuestionAddLevelFunc,
		"experimental_decision_question_add_level", desc)
}

// NewDecisionOptionHandle creates a choice option handle (requires LiteRT-LM
// C API 1.2.0+). Caller must Delete it.
func NewDecisionOptionHandle(id string) (DecisionOption, error) {
	if err := requireAPIVersion(1, 2); err != nil {
		return 0, err
	}
	idPtr, err := cstr.BytePtrFromString(id)
	if err != nil {
		return 0, err
	}
	opt, err := callStatusHandle[DecisionOption](
		experimentalDecisionOptionCreateFunc,
		"experimental_decision_option_create",
		unsafe.Pointer(&idPtr),
	)
	runtime.KeepAlive(idPtr)
	return opt, err
}

// Delete releases a DecisionOption handle. Safe to call on 0.
func (o DecisionOption) Delete() { deleteHandle(o, experimentalDecisionOptionDeleteFunc) }

// SetDescription sets the optional description shown to the model instead of
// the option ID. Passing "" clears the description.
func (o DecisionOption) SetDescription(desc string) error {
	return setHandleString(o, "decision option",
		experimentalDecisionOptionSetDescriptionFunc,
		"experimental_decision_option_set_description", desc)
}

// NewDecisionRequestHandle creates an empty DecisionRequest handle (requires
// LiteRT-LM C API 1.2.0+). Caller must Delete it.
func NewDecisionRequestHandle() (DecisionRequest, error) {
	if err := requireAPIVersion(1, 2); err != nil {
		return 0, err
	}
	return callStatusHandle[DecisionRequest](
		experimentalDecisionRequestCreateFunc,
		"experimental_decision_request_create",
	)
}

// Delete releases a DecisionRequest handle. Safe to call on 0.
func (r DecisionRequest) Delete() { deleteHandle(r, experimentalDecisionRequestDeleteFunc) }

func validateDecisionTemperature(temp float32) error {
	if math.IsNaN(float64(temp)) || math.IsInf(float64(temp), 0) || temp <= 0 {
		return fmt.Errorf("litertlm: decision temperature must be finite and > 0 (got %v): %w", temp, ErrInvalidArgument)
	}
	return nil
}

// SetTemperature sets the softmax temperature applied across all questions in
// the request. temp must be finite and > 0.
func (r DecisionRequest) SetTemperature(temp float32) error {
	if r == 0 {
		return fmt.Errorf("litertlm: experimental_decision_request_set_temperature: invalid decision request")
	}
	if err := validateDecisionTemperature(temp); err != nil {
		return err
	}
	return setHandleScalar(r, "decision request",
		experimentalDecisionRequestSetTemperatureFunc,
		"experimental_decision_request_set_temperature", temp)
}

// AddQuestion appends a copy of q to the request. The caller retains ownership
// of q and may Delete or reuse it after this call returns.
func (r DecisionRequest) AddQuestion(q DecisionQuestion) error {
	if q == 0 {
		return fmt.Errorf("litertlm: experimental_decision_request_add_question: invalid decision question")
	}
	return setHandleConfig(r, "decision request",
		experimentalDecisionRequestAddQuestionFunc,
		"experimental_decision_request_add_question", q)
}

// ---- Low-level DecisionResponse ----

// Delete releases a DecisionResponse handle. Safe to call on 0.
func (r DecisionResponse) Delete() { deleteHandle(r, experimentalDecisionResponseDeleteFunc) }

// NumAnswers returns the number of answers in the response.
func (r DecisionResponse) NumAnswers() (int, error) {
	n, err := getHandleScalarErr[DecisionResponse, uint64](r, "decision response",
		experimentalDecisionResponseGetNumAnswersFunc,
		"experimental_decision_response_get_num_answers")
	if err != nil {
		return 0, err
	}
	return int(n), nil
}

func decisionResponseScalarAt[T any](r DecisionResponse, index int, f *lazyFun, op string) (T, error) {
	var zero T
	if r == 0 {
		return zero, fmt.Errorf("litertlm: %s: invalid decision response", op)
	}
	if index < 0 {
		return zero, fmt.Errorf("litertlm: %s: negative index %d", op, index)
	}
	idx := uint64(index)
	return callStatusScalar[T](f, op, unsafe.Pointer(&r), unsafe.Pointer(&idx))
}

func decisionResponseStringAt(r DecisionResponse, index int, f *lazyFun, op string) (string, error) {
	if r == 0 {
		return "", fmt.Errorf("litertlm: %s: invalid decision response", op)
	}
	if index < 0 {
		return "", fmt.Errorf("litertlm: %s: negative index %d", op, index)
	}
	idx := uint64(index)
	s, _, err := callStatusString(f, op, unsafe.Pointer(&r), unsafe.Pointer(&idx))
	if err != nil {
		return "", err
	}
	return s, nil
}

// AnswerIDAt returns the question ID for the answer at index, copied into Go memory.
func (r DecisionResponse) AnswerIDAt(index int) (string, error) {
	return decisionResponseStringAt(r, index,
		experimentalDecisionResponseGetAnswerIDAtFunc,
		"experimental_decision_response_get_answer_id_at")
}

// AnswerTypeAt returns the DecisionAnswerType for the answer at index.
func (r DecisionResponse) AnswerTypeAt(index int) (DecisionAnswerType, error) {
	v, err := decisionResponseScalarAt[int32](r, index,
		experimentalDecisionResponseGetAnswerTypeAtFunc,
		"experimental_decision_response_get_answer_type_at")
	if err != nil {
		return 0, err
	}
	return DecisionAnswerType(v), nil
}

// ConfidenceAt returns the calibrated confidence in [0, 1] for the answer at index.
func (r DecisionResponse) ConfidenceAt(index int) (float32, error) {
	return decisionResponseScalarAt[float32](r, index,
		experimentalDecisionResponseGetConfidenceAtFunc,
		"experimental_decision_response_get_confidence_at")
}

// NoulAt returns the calibrated true probability in [0, 1] for a noul answer.
func (r DecisionResponse) NoulAt(index int) (float32, error) {
	return decisionResponseScalarAt[float32](r, index,
		experimentalDecisionResponseGetNoulAtFunc,
		"experimental_decision_response_get_noul_at")
}

// NoulValueAt returns the most likely boolean value (noul >= 0.5) for a noul answer.
func (r DecisionResponse) NoulValueAt(index int) (bool, error) {
	v, err := decisionResponseScalarAt[uint8](r, index,
		experimentalDecisionResponseGetNoulValueAtFunc,
		"experimental_decision_response_get_noul_value_at")
	if err != nil {
		return false, err
	}
	return v != 0, nil
}

// ChoiceAt returns the most likely option ID for a choice answer, copied into Go memory.
func (r DecisionResponse) ChoiceAt(index int) (string, error) {
	return decisionResponseStringAt(r, index,
		experimentalDecisionResponseGetChoiceAtFunc,
		"experimental_decision_response_get_choice_at")
}

// ScoreAt returns the expected level sum_k (k * p_k) in [0, K-1] for a score answer.
func (r DecisionResponse) ScoreAt(index int) (float32, error) {
	return decisionResponseScalarAt[float32](r, index,
		experimentalDecisionResponseGetScoreAtFunc,
		"experimental_decision_response_get_score_at")
}

// MostLikelyLevelAt returns the 0-based most likely level index for a score answer.
func (r DecisionResponse) MostLikelyLevelAt(index int) (int, error) {
	v, err := decisionResponseScalarAt[uint64](r, index,
		experimentalDecisionResponseGetMostLikelyLevelAtFunc,
		"experimental_decision_response_get_most_likely_level_at")
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

// NumProbabilitiesAt returns the number of probabilities for a choice or score answer.
func (r DecisionResponse) NumProbabilitiesAt(index int) (int, error) {
	v, err := decisionResponseScalarAt[uint64](r, index,
		experimentalDecisionResponseGetNumProbabilitiesAtFunc,
		"experimental_decision_response_get_num_probabilities_at")
	if err != nil {
		return 0, err
	}
	return int(v), nil
}

// ProbabilitiesAt returns a Go-owned copy of the calibrated probabilities for a
// choice or score answer.
func (r DecisionResponse) ProbabilitiesAt(index int) ([]float32, error) {
	n, err := r.NumProbabilitiesAt(index)
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return []float32{}, nil
	}
	ptr, err := decisionResponseScalarAt[*float32](r, index,
		experimentalDecisionResponseGetProbabilitiesAtFunc,
		"experimental_decision_response_get_probabilities_at")
	if err != nil {
		return nil, err
	}
	return copyCSlice(ptr, uint64(n)), nil
}

// OptionIDsAt returns a Go-owned copy of the option IDs for a choice answer in
// question order, aligned with ProbabilitiesAt.
func (r DecisionResponse) OptionIDsAt(index int) ([]string, error) {
	// Call get_option_ids_at first so non-choice answers (including score answers,
	// which do have probabilities) always return C's ErrNotFound.
	ptr, err := decisionResponseScalarAt[**byte](r, index,
		experimentalDecisionResponseGetOptionIDsAtFunc,
		"experimental_decision_response_get_option_ids_at")
	if err != nil {
		return nil, err
	}
	n, err := r.NumProbabilitiesAt(index)
	if err != nil {
		return nil, err
	}
	if ptr == nil || n == 0 {
		return []string{}, nil
	}
	raw := unsafe.Slice(ptr, n)
	out := make([]string, n)
	for i, p := range raw {
		out[i] = cstr.BytePtrToString(p)
	}
	return out, nil
}

// Answers copies every answer in the response into a Go slice in question order.
// Unknown future DecisionAnswerType values populate ID, Type, and Confidence
// without failing.
func (r DecisionResponse) Answers() ([]DecisionAnswer, error) {
	n, err := r.NumAnswers()
	if err != nil {
		return nil, err
	}
	answers := make([]DecisionAnswer, n)
	for i := range n {
		id, err := r.AnswerIDAt(i)
		if err != nil {
			return nil, err
		}
		typ, err := r.AnswerTypeAt(i)
		if err != nil {
			return nil, err
		}
		conf, err := r.ConfidenceAt(i)
		if err != nil {
			return nil, err
		}
		ans := DecisionAnswer{
			ID:         id,
			Type:       typ,
			Confidence: conf,
		}
		switch typ {
		case DecisionAnswerNoul:
			ans.Noul, err = r.NoulAt(i)
			if err != nil {
				return nil, err
			}
			ans.NoulValue, err = r.NoulValueAt(i)
			if err != nil {
				return nil, err
			}
		case DecisionAnswerChoice:
			ans.Choice, err = r.ChoiceAt(i)
			if err != nil {
				return nil, err
			}
			ans.Probabilities, err = r.ProbabilitiesAt(i)
			if err != nil {
				return nil, err
			}
			ans.OptionIDs, err = r.OptionIDsAt(i)
			if err != nil {
				return nil, err
			}
		case DecisionAnswerScore:
			ans.Score, err = r.ScoreAt(i)
			if err != nil {
				return nil, err
			}
			ans.MostLikelyLevel, err = r.MostLikelyLevelAt(i)
			if err != nil {
				return nil, err
			}
			ans.Probabilities, err = r.ProbabilitiesAt(i)
			if err != nil {
				return nil, err
			}
		}
		answers[i] = ans
	}
	return answers, nil
}

// ---- High-level pure-Go types ----

// DecisionChoiceOption describes one mutually exclusive option in a choice question.
type DecisionChoiceOption struct {
	ID          string
	Description string
}

// NoulQuestionOption configures optional fields on a noul DecisionQuestionSpec.
type NoulQuestionOption func(*DecisionQuestionSpec)

// WithTrueDescription sets the optional description of when a noul question is true.
func WithTrueDescription(desc string) NoulQuestionOption {
	return func(q *DecisionQuestionSpec) { q.TrueDescription = desc }
}

// WithFalseDescription sets the optional description of when a noul question is false.
func WithFalseDescription(desc string) NoulQuestionOption {
	return func(q *DecisionQuestionSpec) { q.FalseDescription = desc }
}

// DecisionQuestionSpec describes a typed decision question evaluated against
// shared text input. Construct via NewNoulQuestion, NewChoiceQuestion, or
// NewScoreQuestion.
type DecisionQuestionSpec struct {
	ID               string
	Type             DecisionAnswerType
	Instructions     string
	TrueDescription  string
	FalseDescription string
	Options          []DecisionChoiceOption
	Levels           []string
}

// NewNoulQuestion constructs a boolean (noul) question specification.
func NewNoulQuestion(id, instructions string, opts ...NoulQuestionOption) DecisionQuestionSpec {
	q := DecisionQuestionSpec{
		ID:           id,
		Type:         DecisionAnswerNoul,
		Instructions: instructions,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&q)
		}
	}
	return q
}

// NewChoiceQuestion constructs a mutually exclusive choice question specification.
// LiteRT-LM accepts 2 to 26 options per question.
func NewChoiceQuestion(id, instructions string, options ...DecisionChoiceOption) DecisionQuestionSpec {
	return DecisionQuestionSpec{
		ID:           id,
		Type:         DecisionAnswerChoice,
		Instructions: instructions,
		Options:      slices.Clone(options),
	}
}

// NewScoreQuestion constructs an ordered-level score question specification.
// levels are ordered from lowest level (0) to highest. LiteRT-LM accepts 2 to 26 levels.
func NewScoreQuestion(id, instructions string, levels ...string) DecisionQuestionSpec {
	return DecisionQuestionSpec{
		ID:           id,
		Type:         DecisionAnswerScore,
		Instructions: instructions,
		Levels:       slices.Clone(levels),
	}
}

// DecisionOptionFunc configures a single Decide or DecideMulti call.
type DecisionOptionFunc func(*decisionCallConfig)

type decisionCallConfig struct {
	temperature *float32
}

// WithDecisionTemperature overrides the softmax temperature applied across all
// questions in a decision call. temp must be finite and > 0.
func WithDecisionTemperature(temp float32) DecisionOptionFunc {
	return func(c *decisionCallConfig) { c.temperature = new(temp) }
}

func resolveDecisionConfig(opts []DecisionOptionFunc) (decisionCallConfig, error) {
	var cfg decisionCallConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.temperature != nil {
		if err := validateDecisionTemperature(*cfg.temperature); err != nil {
			return decisionCallConfig{}, err
		}
	}
	return cfg, nil
}

// DecisionAnswer holds the Go-owned answer for one DecisionQuestionSpec.
type DecisionAnswer struct {
	ID              string
	Type            DecisionAnswerType
	Confidence      float32
	Noul            float32
	NoulValue       bool
	Choice          string
	Score           float32
	MostLikelyLevel int
	Probabilities   []float32
	OptionIDs       []string
}

func runDecision(engine DecisionEngine, inputs []string, questions []DecisionQuestionSpec, opts []DecisionOptionFunc) ([]DecisionAnswer, error) {
	callCfg, err := resolveDecisionConfig(opts)
	if err != nil {
		return nil, err
	}
	for i, spec := range questions {
		switch spec.Type {
		case DecisionAnswerNoul, DecisionAnswerChoice, DecisionAnswerScore:
		default:
			return nil, fmt.Errorf("litertlm: decision question %d (%q): unsupported type %v: %w", i, spec.ID, spec.Type, ErrInvalidArgument)
		}
	}

	req, err := NewDecisionRequestHandle()
	if err != nil {
		return nil, err
	}
	defer req.Delete()

	if callCfg.temperature != nil {
		if err = req.SetTemperature(*callCfg.temperature); err != nil {
			return nil, err
		}
	}
	for _, spec := range questions {
		if err = addDecisionQuestionSpec(req, spec); err != nil {
			return nil, err
		}
	}

	inputHandles := make([]InputData, 0, len(inputs))
	defer deleteInputData(inputHandles)
	for _, text := range inputs {
		in, inErr := NewTextInputString(text)
		if inErr != nil {
			return nil, inErr
		}
		inputHandles = append(inputHandles, in)
	}

	resp, err := engine.Decide(inputHandles, req)
	if err != nil {
		return nil, err
	}
	defer resp.Delete()

	return resp.Answers()
}

func addDecisionQuestionSpec(req DecisionRequest, spec DecisionQuestionSpec) error {
	var (
		q   DecisionQuestion
		err error
	)
	switch spec.Type {
	case DecisionAnswerNoul:
		q, err = NewNoulQuestionHandle(spec.ID, spec.Instructions)
	case DecisionAnswerChoice:
		q, err = NewChoiceQuestionHandle(spec.ID, spec.Instructions)
	case DecisionAnswerScore:
		q, err = NewScoreQuestionHandle(spec.ID, spec.Instructions)
	default:
		return fmt.Errorf("litertlm: unsupported decision question type %v: %w", spec.Type, ErrInvalidArgument)
	}
	if err != nil {
		return err
	}
	defer q.Delete()

	switch spec.Type {
	case DecisionAnswerNoul:
		if spec.TrueDescription != "" {
			if err = q.SetTrueDescription(spec.TrueDescription); err != nil {
				return err
			}
		}
		if spec.FalseDescription != "" {
			if err = q.SetFalseDescription(spec.FalseDescription); err != nil {
				return err
			}
		}
	case DecisionAnswerChoice:
		for _, opt := range spec.Options {
			if err = addDecisionChoiceOption(q, opt); err != nil {
				return err
			}
		}
	case DecisionAnswerScore:
		for _, level := range spec.Levels {
			if err = q.AddLevel(level); err != nil {
				return err
			}
		}
	}

	return req.AddQuestion(q)
}

func addDecisionChoiceOption(q DecisionQuestion, opt DecisionChoiceOption) error {
	h, err := NewDecisionOptionHandle(opt.ID)
	if err != nil {
		return err
	}
	defer h.Delete()
	if opt.Description != "" {
		if err = h.SetDescription(opt.Description); err != nil {
			return err
		}
	}
	return q.AddOption(h)
}

// ---- Shared-engine Client methods ----

// Decide evaluates questions against text using a DecisionEngine lazily created
// from c's underlying Engine (experimental C API 1.2.0+).
//
// When WithSingleThreadedExecution(true) is enabled on c, callers must not
// overlap Decide calls with Generate, Chat, or Session calls on the same
// Client; configure WithMaxQueueDepth to serialize access across the Client.
func (c *Client) Decide(ctx context.Context, text string, questions []DecisionQuestionSpec, opts ...DecisionOptionFunc) ([]DecisionAnswer, error) {
	return c.DecideMulti(ctx, []string{text}, questions, opts...)
}

// DecideMulti evaluates questions against multiple shared text inputs (joined
// with newlines by LiteRT-LM) using a DecisionEngine lazily created from c's
// underlying Engine (experimental C API 1.2.0+).
func (c *Client) DecideMulti(ctx context.Context, inputs []string, questions []DecisionQuestionSpec, opts ...DecisionOptionFunc) ([]DecisionAnswer, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if c == nil {
		return nil, fmt.Errorf("litertlm: Client is nil")
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("litertlm: Decide: at least one text input required: %w", ErrInvalidArgument)
	}
	if len(questions) == 0 {
		return nil, fmt.Errorf("litertlm: Decide: at least one question required: %w", ErrInvalidArgument)
	}

	release, err := c.acquireGate(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	var answers []DecisionAnswer
	if err := c.withEngine(func(engine Engine) error {
		c.decisionMu.Lock()
		defer c.decisionMu.Unlock()
		if ctx != nil {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
		}
		if c.decisionEngine == 0 {
			de, deErr := engine.NewDecisionEngine()
			if deErr != nil {
				return deErr
			}
			c.decisionEngine = de
		}
		var callErr error
		answers, callErr = runDecision(c.decisionEngine, inputs, questions, opts)
		return callErr
	}); err != nil {
		return nil, err
	}
	return answers, nil
}

// ---- Standalone DecisionClient ----

// DecisionClient wraps a standalone LiteRT-LM DecisionEngine and its
// EngineSettings (experimental C API 1.2.0+). Call Close when done.
type DecisionClient struct {
	cfg      clientConfig
	settings EngineSettings
	engine   DecisionEngine
	gate     *boundedGate

	mu     sync.RWMutex
	closed bool

	capsMu sync.Mutex
	caps   *ModelCapabilities
}

// NewDecisionClient loads the LiteRT-LM library, applies opts, and initializes
// a standalone DecisionEngine (experimental C API 1.2.0+). Call Close when
// done.
func NewDecisionClient(ctx context.Context, opts ...Option) (*DecisionClient, error) {
	cfg := clientConfig{
		backend:   defaultBackend,
		maxTokens: defaultMaxTokens,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.err != nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: configuration error: %w", cfg.err)
	}
	cfg.libPath = cmp.Or(cfg.libPath, os.Getenv(envLib))
	cfg.modelPath = cmp.Or(cfg.modelPath, os.Getenv(envModel))

	if err := validateEngineClientConfig("NewDecisionClient", &cfg); err != nil {
		return nil, err
	}
	if cfg.modelPath == "" && cfg.modelFD == nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: model path or raw file descriptor required")
	}

	return runCancellable(ctx,
		func() (*DecisionClient, error) { return buildDecisionClient(cfg) },
		func(c *DecisionClient) { _ = c.Close() },
	)
}

func buildDecisionClient(cfg clientConfig) (*DecisionClient, error) {
	cAPIBackend := translateBackend(cfg.backend)

	if err := Load(cfg.libPath, cAPIBackend, cfg.libName); err != nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}
	if err := requireAPIVersion(1, 2); err != nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}

	cAPIVision, cAPIAudio, caps, err := resolveClientModalities(&cfg, cAPIBackend)
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}

	var settings EngineSettings
	if cfg.modelFD != nil {
		settings, err = NewEngineSettingsFromFD(*cfg.modelFD, cAPIBackend, cAPIVision, cAPIAudio)
	} else {
		settings, err = NewEngineSettings(cfg.modelPath, cAPIBackend, cAPIVision, cAPIAudio)
	}
	if err != nil {
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}
	if err = applySettings(settings, &cfg); err != nil {
		settings.Delete()
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}

	engine, err := NewDecisionEngine(settings)
	if err != nil {
		settings.Delete()
		return nil, fmt.Errorf("litertlm: NewDecisionClient: %w", err)
	}

	return &DecisionClient{
		cfg:      cfg,
		settings: settings,
		engine:   engine,
		gate:     newBoundedGate(cfg.maxQueueDepth),
		caps:     caps,
	}, nil
}

// Close releases the underlying DecisionEngine and EngineSettings handles.
// Safe to call multiple times.
func (c *DecisionClient) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	c.engine.Delete()
	c.settings.Delete()
	c.engine = 0
	c.settings = 0
	return nil
}

func (c *DecisionClient) acquireGate(ctx context.Context) (func(), error) {
	if c == nil {
		return func() {}, nil
	}
	return c.gate.acquire(ctx)
}

func (c *DecisionClient) withEngine(fn func(DecisionEngine) error) error {
	if c == nil {
		return fmt.Errorf("litertlm: DecisionClient is nil")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return fmt.Errorf("litertlm: DecisionClient is closed")
	}
	return fn(c.engine)
}

// Engine returns the underlying DecisionEngine handle for low-level use,
// or 0 if nil or closed. Do not call Delete on the returned handle.
func (c *DecisionClient) Engine() DecisionEngine {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.engine
}

// Settings returns the underlying EngineSettings handle, or 0 if nil or closed.
// Do not call Delete on the returned handle.
func (c *DecisionClient) Settings() EngineSettings {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.settings
}

// Capabilities returns a defensive copy of the model capabilities and metadata
// for the client's model file. The snapshot is cached on the client.
func (c *DecisionClient) Capabilities() (*ModelCapabilities, error) {
	if c == nil || c.cfg.modelPath == "" {
		return nil, fmt.Errorf("litertlm: capabilities inspection requires a file path model source")
	}
	c.capsMu.Lock()
	defer c.capsMu.Unlock()
	if c.caps == nil {
		caps, err := InspectModel(c.cfg.modelPath)
		if err != nil {
			return nil, err
		}
		c.caps = caps
	}
	return c.caps.Clone(), nil
}

// Decide evaluates questions against text on the standalone DecisionEngine.
func (c *DecisionClient) Decide(ctx context.Context, text string, questions []DecisionQuestionSpec, opts ...DecisionOptionFunc) ([]DecisionAnswer, error) {
	return c.DecideMulti(ctx, []string{text}, questions, opts...)
}

// DecideMulti evaluates questions against multiple shared text inputs (joined
// with newlines by LiteRT-LM) on the standalone DecisionEngine.
func (c *DecisionClient) DecideMulti(ctx context.Context, inputs []string, questions []DecisionQuestionSpec, opts ...DecisionOptionFunc) ([]DecisionAnswer, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if c == nil {
		return nil, fmt.Errorf("litertlm: DecisionClient is nil")
	}
	if len(inputs) == 0 {
		return nil, fmt.Errorf("litertlm: Decide: at least one text input required: %w", ErrInvalidArgument)
	}
	if len(questions) == 0 {
		return nil, fmt.Errorf("litertlm: Decide: at least one question required: %w", ErrInvalidArgument)
	}

	release, err := c.acquireGate(ctx)
	if err != nil {
		return nil, err
	}
	defer release()

	var answers []DecisionAnswer
	if err := c.withEngine(func(engine DecisionEngine) error {
		if ctx != nil {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
		}
		var callErr error
		answers, callErr = runDecision(engine, inputs, questions, opts)
		return callErr
	}); err != nil {
		return nil, err
	}
	return answers, nil
}
