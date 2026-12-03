package litertlm

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type toolChoiceKind uint8

const (
	toolChoiceUnset toolChoiceKind = iota
	toolChoiceMode
	toolChoiceFunction
	toolChoiceAllowedTools
	toolChoiceRawJSON
)

type toolChoiceFunctionRef struct {
	Name string `json:"name"`
}

// Field order matches alphabetical map-key marshaling (`function` < `type`)
// expected by existing serialization callers and tests.
type toolChoiceFunctionPayload struct {
	Function toolChoiceFunctionRef `json:"function"`
	Type     string                `json:"type"`
}

// Field order (`allowed_tools` < `type`, `mode` < `tools`) preserves stable
// wire formatting.
type toolChoiceAllowedPayload struct {
	AllowedTools toolChoiceAllowedSpec `json:"allowed_tools"`
	Type         string                `json:"type"`
}

type toolChoiceAllowedSpec struct {
	Mode  string                      `json:"mode"`
	Tools []toolChoiceFunctionPayload `json:"tools"`
}

// ToolChoice specifies per-turn OpenAI-compatible tool selection policy for
// constrained decoding (requires LiteRT-LM C API 1.1.0+).
type ToolChoice struct {
	kind         toolChoiceKind
	mode         string // pre-encoded JSON string literal when kind == toolChoiceMode
	functionName string
	allowedMode  string
	allowedNames []string
	rawJSON      string
}

// ToolChoiceAuto lets the model decide whether to call a tool or reply directly.
func ToolChoiceAuto() ToolChoice { return ToolChoice{kind: toolChoiceMode, mode: `"auto"`} }

// ToolChoiceNone prevents tool calls on the turn.
func ToolChoiceNone() ToolChoice { return ToolChoice{kind: toolChoiceMode, mode: `"none"`} }

// ToolChoiceRequired forces at least one tool call from the registered tools.
func ToolChoiceRequired() ToolChoice { return ToolChoice{kind: toolChoiceMode, mode: `"required"`} }

// ToolChoiceFunction forces invocation of the named function.
func ToolChoiceFunction(name string) ToolChoice {
	return ToolChoice{kind: toolChoiceFunction, functionName: name}
}

// ToolChoiceAllowedTools restricts callable tools to names using mode ("auto" or "required").
func ToolChoiceAllowedTools(mode string, names ...string) ToolChoice {
	return ToolChoice{
		kind:         toolChoiceAllowedTools,
		allowedMode:  mode,
		allowedNames: slices.Clone(names),
	}
}

// ToolChoiceRawJSON passes an explicit OpenAI tool_choice JSON value verbatim.
func ToolChoiceRawJSON(rawJSON string) ToolChoice {
	return ToolChoice{kind: toolChoiceRawJSON, rawJSON: rawJSON}
}

// IsZero reports whether t represents an unset ToolChoice.
func (t ToolChoice) IsZero() bool { return t.kind == toolChoiceUnset }

// JSON encodes t as an OpenAI tool_choice JSON string expected by the C API.
func (t ToolChoice) JSON() (string, error) {
	switch t.kind {
	case toolChoiceUnset:
		return "", nil
	case toolChoiceMode:
		return t.mode, nil
	case toolChoiceRawJSON:
		if strings.TrimSpace(t.rawJSON) == "" {
			return "", fmt.Errorf("tool choice raw JSON must not be empty")
		}
		if !json.Valid([]byte(t.rawJSON)) {
			return "", fmt.Errorf("tool choice raw JSON is invalid")
		}
		return t.rawJSON, nil
	case toolChoiceFunction:
		if t.functionName == "" {
			return "", fmt.Errorf("tool choice function name must not be empty")
		}
		b, err := json.Marshal(toolChoiceFunctionPayload{
			Function: toolChoiceFunctionRef{Name: t.functionName},
			Type:     "function",
		})
		if err != nil {
			return "", fmt.Errorf("marshal tool choice function: %w", err)
		}
		return string(b), nil
	case toolChoiceAllowedTools:
		mode := cmp.Or(t.allowedMode, "auto")
		if mode != "auto" && mode != "required" {
			return "", fmt.Errorf("tool choice allowed_tools mode must be \"auto\" or \"required\", got %q", mode)
		}
		if len(t.allowedNames) == 0 {
			return "", fmt.Errorf("tool choice allowed_tools requires at least one tool name")
		}
		tools := make([]toolChoiceFunctionPayload, len(t.allowedNames))
		for i, name := range t.allowedNames {
			if name == "" {
				return "", fmt.Errorf("tool choice allowed_tools entry must not be empty")
			}
			tools[i] = toolChoiceFunctionPayload{
				Function: toolChoiceFunctionRef{Name: name},
				Type:     "function",
			}
		}
		b, err := json.Marshal(toolChoiceAllowedPayload{
			AllowedTools: toolChoiceAllowedSpec{
				Mode:  mode,
				Tools: tools,
			},
			Type: "allowed_tools",
		})
		if err != nil {
			return "", fmt.Errorf("marshal tool choice allowed_tools: %w", err)
		}
		return string(b), nil
	default:
		return "", fmt.Errorf("unknown tool choice kind %d", t.kind)
	}
}
