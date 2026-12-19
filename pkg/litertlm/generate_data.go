package litertlm

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// GenerateData[T] / GenerateDataMulti[T] route structured output
// through a synthesized capture tool when T is a struct. The model
// invokes that tool; the C-side model_data_processor extracts the
// arguments between family-specific markers under strict JSON parsing
// and hands them back as a typed value.
//
// When the synthesized-tool path is unavailable (T is not a struct,
// chat construction failed, or the model declined to call the tool)
// the function falls through to a prompt-engineered fallback that
// augments the prompt with a JSON-shape instruction, generates, and
// runs extractJSONForType over the response.

// defaultSchemaInstruction is a template with one %s placeholder for
// the shape hint, used by the fallback path. Imperative and short;
// explicitly forbids markdown fences.
const defaultSchemaInstruction = "Respond with valid JSON only — no commentary, no markdown fences.\n" +
	"The output must match this shape:\n%s"

// captureDirective prepends to the user's prompt on the tool-call
// path. Directs the model to deliver the answer as the synthesized
// tool's arguments rather than as free-form text.
const captureDirective = "Respond by calling the available tool with the structured value as its arguments. " +
	"Do not write any text outside the tool call.\n\n"

// GenerateData is the text-only convenience wrapper over
// GenerateDataMulti.
//
// On parse-path failure after the final attempt the caller receives a
// *GenerateDataError; use errors.As to inspect Phase / Raw / Attempts.
// Generate-phase errors (ctx cancellation, FFI failure) propagate
// immediately and do not trigger retries.
func GenerateData[T any](ctx context.Context, c *Client, prompt string, opts ...RuntimeOption) (*T, error) {
	return GenerateDataMulti[T](ctx, c, []Part{Text(prompt)}, opts...)
}

// GenerateDataMulti is the multimodal sibling of GenerateData. parts
// may carry text, image, and audio segments.
//
// Each attempt tries the synthesized-tool path first, then falls
// through to the prompt-engineered path if the tool-call did not
// deliver a value. Retries (WithRetries(n)) repeat the full sequence
// up to 1+n times. Generate-phase errors propagate immediately.
func GenerateDataMulti[T any](ctx context.Context, c *Client, parts []Part, opts ...RuntimeOption) (*T, error) {
	if c == nil {
		return nil, fmt.Errorf("litertlm: GenerateDataMulti: nil client")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	t := reflect.TypeFor[T]()
	shape, err := shapeOf(t)
	if err != nil {
		return nil, fmt.Errorf("litertlm: GenerateDataMulti: %w", err)
	}

	cfg := resolveRuntimeConfig(opts)
	if cfg.hasPendingMessage {
		return nil, fmt.Errorf("litertlm: GenerateDataMulti: WithHasPendingMessage is only supported on Chat: %w", ErrInvalidArgument)
	}
	if cerr := ctx.Err(); cerr != nil {
		return nil, cerr
	}
	release, err := c.acquireGate(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	augmentedParts := injectSchema(parts, formatSchemaInstruction(cfg.schemaInstruction, shape))

	var lastErr error
	for attempt := 1; attempt <= 1+cfg.retries; attempt++ {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}

		if result := tryCaptureToolSilent[T](ctx, c, parts, opts); result != nil {
			return result, nil
		}
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}

		result, err := generateDataPromptEngineered[T](ctx, c, t, augmentedParts, cfg, attempt)
		if err == nil {
			return result, nil
		}
		if gdErr, ok := errors.AsType[*GenerateDataError](err); ok && gdErr.Phase == "generate" {
			return nil, err
		}
		lastErr = err
	}
	return nil, lastErr
}

func formatSchemaInstruction(instruction, shape string) string {
	instruction = cmp.Or(instruction, defaultSchemaInstruction)
	if strings.Contains(instruction, "%s") {
		return strings.Replace(instruction, "%s", shape, 1)
	}
	return instruction + "\n" + shape
}

// tryCaptureToolSilent runs the synthesized-tool capture path for T.
// Returns the captured value on success, nil otherwise. All failures
// (errCaptureToolUnsuitable, NewChat failure, transport error, the
// model declining to call the tool) are silent so the caller can fall
// through to the prompt-engineered path. ctx cancellation is observed
// via the caller's subsequent ctx.Err() check.
func tryCaptureToolSilent[T any](ctx context.Context, c *Client, parts []Part, opts []RuntimeOption) *T {
	tool, err := getOrSynthesizeCaptureTool[T](c)
	if err != nil {
		return nil
	}

	var captured *T
	callCtx := context.WithValue(ctx, captureKey[T]{}, &captured)

	chat, err := c.newChatUngated(callCtx, WithTool(tool), WithMaxToolHops(1))
	if err != nil {
		return nil
	}
	defer func() { _ = chat.Close() }()

	if _, err := chat.SendMulti(callCtx, augmentForToolUse(parts), opts...); err != nil {
		return nil
	}
	return captured
}

// generateDataPromptEngineered is the fallback: generate from the
// schema-augmented prompt and tolerantly parse the response. attempt is
// 1-indexed and used solely for error reporting; the outer retry loop
// in GenerateDataMulti drives iteration.
func generateDataPromptEngineered[T any](
	ctx context.Context, c *Client, t reflect.Type, augmentedParts []Part, cfg runtimeConfig, attempt int,
) (*T, error) {
	text, _, err := c.runConversationUngated(ctx, augmentedParts, cfg)
	if err != nil {
		return nil, &GenerateDataError{
			Phase:    "generate",
			Err:      err,
			Attempts: attempt,
		}
	}

	extracted, err := extractJSONForType(text, t)
	if err != nil {
		return nil, &GenerateDataError{
			Phase:    "parse",
			Err:      err,
			Raw:      text,
			Attempts: attempt,
		}
	}

	out := new(T)
	if err := json.Unmarshal([]byte(extracted), out); err != nil {
		return nil, &GenerateDataError{
			Phase:    "parse",
			Err:      err,
			Raw:      text,
			Attempts: attempt,
		}
	}
	return out, nil
}

// GenerateDataError describes a structured-output failure. Phase
// distinguishes "generate" (the underlying model call failed) from
// "parse" (the model produced text but it could not be unmarshalled
// into T). Raw holds the model output for parse-phase failures so
// callers can log or display the offending response.
//
// Use errors.As to extract this from a GenerateData error return:
//
//	var gd *GenerateDataError
//	if errors.As(err, &gd) && gd.Phase == "parse" { ... }
type GenerateDataError struct {
	Phase    string // "generate" or "parse"
	Err      error
	Raw      string // populated on parse-phase failures
	Attempts int    // 1-indexed
}

func (e *GenerateDataError) Error() string {
	if e == nil {
		return "<nil GenerateDataError>"
	}
	return fmt.Sprintf("litertlm: GenerateData %s phase failed after %d attempt(s): %v",
		e.Phase, e.Attempts, e.Err)
}

func (e *GenerateDataError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func injectSchema(parts []Part, instruction string) []Part {
	return prependToLastTextPart(parts, instruction, "\n\n")
}

func augmentForToolUse(parts []Part) []Part {
	return prependToLastTextPart(parts, captureDirective, "")
}

// prependToLastTextPart returns a copy of parts with prefix+sep prepended to
// the last text Part, or appends Text(prefix) when no text Part exists.
func prependToLastTextPart(parts []Part, prefix, sep string) []Part {
	out := slices.Clone(parts)
	for i := len(out) - 1; i >= 0; i-- {
		if out[i].kind == partText {
			out[i].text = prefix + sep + out[i].text
			return out
		}
	}
	return append(out, Text(prefix))
}
