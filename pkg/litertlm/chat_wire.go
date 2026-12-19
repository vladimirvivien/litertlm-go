package litertlm

import (
	"encoding/json"
	"fmt"
	"strings"
)

type toolResult struct {
	name     string
	response any
}

func concatTextParts(parts []replyContentPart) (string, bool) {
	if len(parts) == 1 && parts[0].Type == "text" {
		return parts[0].Text, true
	}
	var b strings.Builder
	found := false
	for _, p := range parts {
		if p.Type == "text" {
			found = true
			b.WriteString(p.Text)
		}
	}
	return b.String(), found
}

func stripToolQuoteMarkers(calls []ToolCall) {
	for i := range calls {
		args := calls[i].Function.Arguments
		for k, v := range args {
			if s, ok := v.(string); ok {
				args[k] = strings.ReplaceAll(s, `<|"|>`, "")
			}
		}
	}
}

func extractStreamChunkText(raw string) string {
	if raw == "" {
		return ""
	}
	var msg struct {
		Content []replyContentPart `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return raw
	}
	text, _ := concatTextParts(msg.Content)
	return text
}

func extractStreamEnvelope(raw string) (string, []ToolCall) {
	if raw == "" {
		return "", nil
	}
	var msg struct {
		Content   []replyContentPart `json:"content,omitempty"`
		ToolCalls []ToolCall         `json:"tool_calls,omitempty"`
	}
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return raw, nil
	}
	stripToolQuoteMarkers(msg.ToolCalls)
	text, _ := concatTextParts(msg.Content)
	return text, msg.ToolCalls
}

func buildOptionalArgs(cfg runtimeConfig) (o OptionalArgs, err error) {
	hasConstraint := cfg.constraintType != ConstraintNone || cfg.constraintPattern != ""
	hasToolChoice := !cfg.toolChoice.IsZero()
	if cfg.visualTokenBudget == nil && cfg.maxOutputTokens <= 0 &&
		cfg.thinking == nil && !hasConstraint && !hasToolChoice && !cfg.hasPendingMessage &&
		cfg.repetitionPenalty == nil && cfg.noRepeatNgram == nil && cfg.suppressTokens == nil {
		return 0, nil
	}
	o, err = NewOptionalArgs()
	if err != nil {
		return 0, fmt.Errorf("litertlm: per-call options: %w", err)
	}
	defer func() {
		if err != nil {
			o.Delete()
			o = 0
		}
	}()
	wrap := func(e error) error {
		return fmt.Errorf("litertlm: per-call options: %w", e)
	}
	if cfg.visualTokenBudget != nil {
		if e := o.SetVisualTokenBudget(*cfg.visualTokenBudget); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.maxOutputTokens > 0 {
		if e := o.SetMaxOutputTokens(cfg.maxOutputTokens); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.thinking != nil {
		if e := o.SetThinkingConfig(cfg.thinking); e != nil {
			return 0, wrap(e)
		}
	}
	if hasConstraint {
		if e := o.SetConstraint(cfg.constraintType, cfg.constraintPattern); e != nil {
			return 0, wrap(e)
		}
	}
	if hasToolChoice {
		rawTC, encErr := cfg.toolChoice.JSON()
		if encErr != nil {
			return 0, wrap(encErr)
		}
		if e := o.SetToolChoice(rawTC); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.hasPendingMessage {
		if e := o.SetHasPendingMessage(true); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.repetitionPenalty != nil {
		if e := o.SetRepetitionPenalty(cfg.repetitionPenalty); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.noRepeatNgram != nil {
		if e := o.SetNoRepeatNgram(cfg.noRepeatNgram); e != nil {
			return 0, wrap(e)
		}
	}
	if cfg.suppressTokens != nil {
		if e := o.SetSuppressTokens(cfg.suppressTokens); e != nil {
			return 0, wrap(e)
		}
	}
	return o, nil
}

type (
	wireToolEntry struct {
		Function wireToolFunction `json:"function"`
		Type     string           `json:"type"`
	}
	wireToolFunction struct {
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Parameters  map[string]any `json:"parameters"`
	}
	wireMessage struct {
		Role    string `json:"role"`
		Content []any  `json:"content"`
	}
	wireToolResultItem struct {
		Name     string `json:"name"`
		Response any    `json:"response"`
	}
	wireToolResultMessage struct {
		Role    string               `json:"role"`
		Content []wireToolResultItem `json:"content"`
	}
)

func encodeSystemPrompt(cfg chatConfig) (string, error) {
	if !cfg.systemPromptSet {
		return "", nil
	}
	b, err := json.Marshal(cfg.systemPrompt)
	if err != nil {
		return "", fmt.Errorf("marshal system prompt: %w", err)
	}
	return string(b), nil
}

func encodeTools(defs []ToolDefinition) (string, error) {
	if len(defs) == 0 {
		return "", nil
	}
	list := make([]wireToolEntry, len(defs))
	for i, d := range defs {
		list[i] = wireToolEntry{
			Type: "function",
			Function: wireToolFunction{
				Name:        d.Name(),
				Description: d.Description(),
				Parameters:  d.Parameters(),
			},
		}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", fmt.Errorf("marshal tools: %w", err)
	}
	return string(b), nil
}

func encodeMessages(msgs []Message) (string, error) {
	if len(msgs) == 0 {
		return "", nil
	}
	list := make([]wireMessage, len(msgs))
	for i, m := range msgs {
		if m.Role == "" {
			return "", fmt.Errorf("litertlm: initial message %d: empty role", i)
		}
		content, err := renderPartsContent(m.Parts)
		if err != nil {
			return "", fmt.Errorf("litertlm: initial message %d: %w", i, err)
		}
		list[i] = wireMessage{
			Role:    m.Role,
			Content: content,
		}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "", fmt.Errorf("marshal initial messages: %w", err)
	}
	return string(b), nil
}

func encodeToolResults(results []toolResult) (string, error) {
	content := make([]wireToolResultItem, len(results))
	for i, r := range results {
		content[i] = wireToolResultItem{Name: r.name, Response: r.response}
	}
	b, err := json.Marshal(wireToolResultMessage{
		Role:    "tool",
		Content: content,
	})
	if err != nil {
		return "", fmt.Errorf("marshal tool results: %w", err)
	}
	return string(b), nil
}

// assistantText extracts and concatenates all text-typed content items from the
// assistant reply envelope returned by Conversation.SendMessage.
func assistantText(envelope string) (string, error) {
	var env struct {
		Content []replyContentPart `json:"content"`
	}
	if err := json.Unmarshal([]byte(envelope), &env); err != nil {
		return "", fmt.Errorf("litertlm: parse assistant envelope: %w", err)
	}
	text, ok := concatTextParts(env.Content)
	if !ok {
		return "", fmt.Errorf("litertlm: no text part in assistant reply: %s", truncateForErr(envelope, 256))
	}
	return text, nil
}

func truncateForErr(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}
