package litertlm

// ThinkingBudgetUnlimited disables the per-turn reasoning token cap when
// passed as ThinkingConfig.TokenBudget.
const ThinkingBudgetUnlimited = -1

// ThinkingConfig configures model reasoning/thinking generation. Zero
// TokenBudget preserves the C-side unlimited (-1) budget default; pass
// ThinkingBudgetUnlimited (-1) or a positive integer to set the reasoning
// token limit explicitly.
//
// Reasoning tokens count against WithMaxOutputTokens (and the engine's
// WithMaxTokens). Size WithMaxOutputTokens >= TokenBudget + expectedAnswerTokens
// so reasoning does not exhaust the output budget before visible answer text.
type ThinkingConfig struct {
	Enabled     bool
	TokenBudget int
}

type thinkingConfigHandle uintptr

func (h thinkingConfigHandle) delete() { deleteHandle(h, thinkingConfigDeleteFunc) }

func newThinkingConfigHandle(cfg ThinkingConfig) (h thinkingConfigHandle, err error) {
	h, err = callStatusHandle[thinkingConfigHandle](
		thinkingConfigCreateFunc,
		"thinking_config_create",
	)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			h.delete()
			h = 0
		}
	}()
	if err = setHandleBool(h, "thinking config",
		thinkingConfigSetEnableThinkingFunc,
		"thinking_config_set_enable_thinking", cfg.Enabled); err != nil {
		return
	}
	if cfg.TokenBudget != 0 {
		if err = setHandleScalar(h, "thinking config",
			thinkingConfigSetThinkingTokenBudgetFunc,
			"thinking_config_set_thinking_token_budget", int32(cfg.TokenBudget)); err != nil {
			return
		}
	}
	return h, nil
}
