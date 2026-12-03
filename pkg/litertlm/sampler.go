package litertlm

import (
	"fmt"
	"math"
	"unsafe"
)

// SamplerParams configures token sampling for generation. It is materialized
// into an opaque C `LiteRtLmSamplerParams*` handle when passed to
// SessionConfig.SetSamplerParams.
type SamplerParams struct {
	Type        SamplerType
	TopK        int32
	TopP        float32
	Temperature float32
	Seed        int32
}

// DefaultSamplerParams returns a reasonable greedy default. Callers may mutate
// the returned value before passing it to SessionConfig.SetSamplerParams.
func DefaultSamplerParams() SamplerParams {
	return SamplerParams{
		Type:        SamplerGreedy,
		TopK:        1,
		TopP:        1.0,
		Temperature: 0.0,
		Seed:        0,
	}
}

type samplerParamsHandle uintptr

func (h samplerParamsHandle) delete() { deleteHandle(h, samplerParamsDeleteFunc) }

func invalidSamplerArg(msg string) error {
	return &CError{
		Op:      "sampler_params_create",
		Code:    StatusInvalidArgument,
		Message: msg,
	}
}

func isInvalidFloat32(v float32) bool {
	f := float64(v)
	return math.IsNaN(f) || math.IsInf(f, 0)
}

func validateSamplerParams(p SamplerParams) error {
	switch p.Type {
	case SamplerTypeUnspecified, SamplerGreedy, SamplerTopK, SamplerTopP:
	default:
		return invalidSamplerArg(fmt.Sprintf("unknown sampler type %d", p.Type))
	}
	if p.Type == SamplerGreedy {
		return nil
	}
	if p.Type == SamplerTopP || (p.Type == SamplerTypeUnspecified && p.TopP != 0) {
		if isInvalidFloat32(p.TopP) || p.TopP < 0 || p.TopP > 1 {
			return invalidSamplerArg(fmt.Sprintf("top_p must be finite and in [0, 1], got %v", p.TopP))
		}
	}
	if p.Type == SamplerTopK || p.Type == SamplerTopP || (p.Type == SamplerTypeUnspecified && p.Temperature != 0) {
		if isInvalidFloat32(p.Temperature) || p.Temperature < 0 {
			return invalidSamplerArg(fmt.Sprintf("temperature must be finite and >= 0, got %v", p.Temperature))
		}
	}
	return nil
}

func newSamplerParamsHandle(p SamplerParams) (h samplerParamsHandle, err error) {
	if err = validateSamplerParams(p); err != nil {
		return 0, err
	}

	typ := int32(p.Type)
	h, err = callStatusHandle[samplerParamsHandle](
		samplerParamsCreateFunc,
		"sampler_params_create",
		unsafe.Pointer(&typ),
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

	if p.Type == SamplerGreedy {
		// Greedy ignores top_k, top_p, temperature, and seed per c/engine.h.
		return h, nil
	}

	if p.Type == SamplerTopK || p.Type == SamplerTopP || p.TopK != 0 {
		if err = setHandleScalar(h, "sampler params", samplerParamsSetTopKFunc, "sampler_params_set_top_k", p.TopK); err != nil {
			return
		}
	}
	if p.Type == SamplerTopP || p.TopP != 0 {
		if err = setHandleScalar(h, "sampler params", samplerParamsSetTopPFunc, "sampler_params_set_top_p", p.TopP); err != nil {
			return
		}
	}
	if p.Temperature != 0 {
		if err = setHandleScalar(h, "sampler params", samplerParamsSetTemperatureFunc, "sampler_params_set_temperature", p.Temperature); err != nil {
			return
		}
	}
	if p.Seed != 0 {
		if err = setHandleScalar(h, "sampler params", samplerParamsSetSeedFunc, "sampler_params_set_seed", p.Seed); err != nil {
			return
		}
	}
	return h, nil
}
