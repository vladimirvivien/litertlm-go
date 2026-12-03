package litertlm

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestDefaultSamplerParams(t *testing.T) {
	p := DefaultSamplerParams()
	if p.Type != SamplerGreedy {
		t.Errorf("Type = %d, want SamplerGreedy", p.Type)
	}
	if p.TopK != 1 {
		t.Errorf("TopK = %d, want 1", p.TopK)
	}
	if p.TopP != 1.0 {
		t.Errorf("TopP = %v, want 1.0", p.TopP)
	}
	if p.Temperature != 0.0 {
		t.Errorf("Temperature = %v, want 0.0", p.Temperature)
	}
	if p.Seed != 0 {
		t.Errorf("Seed = %d, want 0", p.Seed)
	}
}

func TestSessionConfig_SetSamplerParams_ZeroHandle(t *testing.T) {
	var cfg SessionConfig
	err := cfg.SetSamplerParams(DefaultSamplerParams())
	if err == nil || !strings.Contains(err.Error(), "invalid session config") {
		t.Errorf("expected invalid session config error, got %v", err)
	}
}

func TestValidateSamplerParams(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))

	tests := []struct {
		name    string
		params  SamplerParams
		wantErr bool
	}{
		{name: "default greedy", params: DefaultSamplerParams()},
		{name: "greedy ignores numeric NaN", params: SamplerParams{Type: SamplerGreedy, TopP: nan, Temperature: nan}},
		{name: "valid top_k", params: SamplerParams{Type: SamplerTopK, TopK: 40, Temperature: 0.7}},
		{name: "valid top_p", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: 0.95, Temperature: 0}},
		{name: "unspecified zero", params: SamplerParams{Type: SamplerTypeUnspecified}},
		{name: "top_p NaN", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: nan}, wantErr: true},
		{name: "top_p Inf", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: inf}, wantErr: true},
		{name: "top_p below zero", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: -0.1}, wantErr: true},
		{name: "top_p above one", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: 1.1}, wantErr: true},
		{name: "top_k temperature NaN", params: SamplerParams{Type: SamplerTopK, TopK: 40, Temperature: nan}, wantErr: true},
		{name: "top_p temperature Inf", params: SamplerParams{Type: SamplerTopP, TopK: 40, TopP: 0.9, Temperature: inf}, wantErr: true},
		{name: "top_k negative temperature", params: SamplerParams{Type: SamplerTopK, TopK: 40, Temperature: -0.5}, wantErr: true},
		{name: "unspecified NaN temperature", params: SamplerParams{Type: SamplerTypeUnspecified, Temperature: nan}, wantErr: true},
		{name: "unspecified NaN top_p", params: SamplerParams{Type: SamplerTypeUnspecified, TopP: nan}, wantErr: true},
		{name: "unknown sampler type", params: SamplerParams{Type: SamplerType(99)}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateSamplerParams(tc.params)
			if tc.wantErr {
				if !errors.Is(err, ErrInvalidArgument) {
					t.Errorf("validateSamplerParams(%+v) = %v, want ErrInvalidArgument", tc.params, err)
				}
				return
			}
			if err != nil {
				t.Errorf("validateSamplerParams(%+v) unexpected error: %v", tc.params, err)
			}
		})
	}

	if _, err := newSamplerParamsHandle(SamplerParams{Type: SamplerTopP, TopP: nan}); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("newSamplerParamsHandle(NaN) = %v, want ErrInvalidArgument", err)
	}
}
