package litertlm

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"reflect"
)

// captureKey[T] is the context.Value key the synthesized capture tool
// reads at dispatch time to find the per-call destination pointer.
// Generic over T so distinct types in the same Client don't collide.
type captureKey[T any] struct{}

// errCaptureToolUnsuitable signals that T cannot be expressed as a
// JSON-Schema object (e.g. T is a slice, map, or scalar). The
// synthesized-tool path is unavailable; the caller falls through to
// the prompt-engineered path.
var errCaptureToolUnsuitable = errors.New("litertlm: capture tool unsuitable for type")

// captureToolName returns a deterministic, reserved-prefixed tool name
// derived from T's package path and reflect.Type.String(). The hash is FNV-1a
// 64-bit; short, alphanumeric, stable across runs, and distinct across packages.
func captureToolName[T any]() string {
	return captureToolNameForType(reflect.TypeFor[T]())
}

func captureToolNameForType(t reflect.Type) string {
	base := t
	for base.Kind() == reflect.Pointer {
		base = base.Elem()
	}
	h := fnv.New64a()
	h.Write([]byte(base.PkgPath()))
	h.Write([]byte{0})
	h.Write([]byte(t.String()))
	return fmt.Sprintf("%scapture_%016x", reservedToolNamePrefix, h.Sum64())
}

// captureDescription is the model-facing tool description. The wording
// is a direct instruction so the model invokes the tool exactly once
// with the structured value as its arguments.
func captureDescription(t reflect.Type) string {
	return fmt.Sprintf(
		"Deliver the requested structured value as the arguments to this tool. "+
			"Call this tool exactly once. Do not call any other tool. "+
			"Do not emit any text outside the tool call. "+
			"The arguments object conforms to the JSON-Schema for type %s.",
		t.String())
}

func lookupCaptureTool[T any](c *Client, t reflect.Type, name string) (*ManagedTool[T, struct{}], error) {
	if existing, ok := c.captureTools[t]; ok {
		typed, ok := existing.(*ManagedTool[T, struct{}])
		if !ok {
			return nil, fmt.Errorf("litertlm: capture tool slot %q occupied by incompatible type", name)
		}
		return typed, nil
	}
	return nil, nil
}

// getOrSynthesizeCaptureTool returns the cached capture tool for T,
// registering it on first call. The handler reads the per-call
// destination from ctx.Value(captureKey[T]{}) and writes the typed
// input into it.
//
// Returns errCaptureToolUnsuitable when T is not a struct (and thus
// has no JSON-Schema object representation). Callers should treat
// that sentinel as a signal to fall back to the prompt-engineered
// GenerateData path.
func getOrSynthesizeCaptureTool[T any](c *Client) (*ManagedTool[T, struct{}], error) {
	if c == nil {
		return nil, fmt.Errorf("litertlm: getOrSynthesizeCaptureTool: nil client")
	}

	t := reflect.TypeFor[T]()
	params, err := paramsSchemaOf(t)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errCaptureToolUnsuitable, t.String(), err)
	}

	name := captureToolNameForType(t)

	c.toolsMu.Lock()
	typed, err := lookupCaptureTool[T](c, t, name)
	c.toolsMu.Unlock()
	if err != nil || typed != nil {
		return typed, err
	}

	tool := &ManagedTool[T, struct{}]{
		name:        name,
		description: captureDescription(t),
		handler:     captureHandler[T](),
		parameters:  params,
		errPolicy:   ToolPolicyReturnOnError,
	}

	c.toolsMu.Lock()
	defer c.toolsMu.Unlock()
	if typed, err := lookupCaptureTool[T](c, t, name); err != nil || typed != nil {
		return typed, err
	}
	if c.captureTools == nil {
		c.captureTools = map[reflect.Type]ToolDefinition{}
	}
	if c.tools == nil {
		c.tools = map[string]ToolDefinition{}
	}
	c.captureTools[t] = tool
	c.tools[name] = tool
	return tool, nil
}

// captureHandler is the shared closure all GenerateData[T] calls of a
// given T route through. At dispatch time it pulls the per-call
// destination pointer from ctx.Value and writes the typed input.
// Concurrent calls with distinct contexts each see their own slot.
func captureHandler[T any]() func(context.Context, T) (struct{}, error) {
	return func(ctx context.Context, in T) (struct{}, error) {
		slot, ok := ctx.Value(captureKey[T]{}).(**T)
		if !ok || slot == nil {
			return struct{}{}, nil
		}
		v := in
		*slot = &v
		return struct{}{}, nil
	}
}
