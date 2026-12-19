package litertlm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// TestOption_Defaults verifies the unconfigured config keeps zero
// values for everything except the fields New() initialises before
// applying user options.
func TestOption_Defaults(t *testing.T) {
	cfg := clientConfig{}
	for _, opt := range []Option{} {
		opt(&cfg)
	}
	if cfg.libPath != "" {
		t.Errorf("libPath = %q, want empty", cfg.libPath)
	}
	if cfg.modelPath != "" {
		t.Errorf("modelPath = %q, want empty", cfg.modelPath)
	}
	if cfg.activationDataType != nil {
		t.Errorf("activationDataType should default to nil")
	}
	if cfg.speculativeDecodingEnabled != nil {
		t.Errorf("speculativeDecodingEnabled should default to nil")
	}
}

// TestOption_LibAndModel exercises the simple string Options.
func TestOption_LibAndModel(t *testing.T) {
	cfg := clientConfig{}
	WithLib("/tmp/lib")(&cfg)
	WithModel("/tmp/model.litertlm")(&cfg)
	if cfg.libPath != "/tmp/lib" {
		t.Errorf("libPath = %q", cfg.libPath)
	}
	if cfg.modelPath != "/tmp/model.litertlm" {
		t.Errorf("modelPath = %q", cfg.modelPath)
	}
}

// TestOption_DispatchLibDir threads WithDispatchLibDir through.
func TestOption_DispatchLibDir(t *testing.T) {
	cfg := clientConfig{}
	if cfg.dispatchLibDir != "" {
		t.Fatalf("dispatchLibDir should default to empty")
	}
	WithDispatchLibDir("/opt/litert-dispatch")(&cfg)
	if cfg.dispatchLibDir != "/opt/litert-dispatch" {
		t.Errorf("dispatchLibDir = %q", cfg.dispatchLibDir)
	}
}

// TestOption_MaxImages threads WithMaxImages through.
func TestOption_MaxImages(t *testing.T) {
	cfg := clientConfig{}
	if cfg.maxImages != nil {
		t.Fatalf("maxImages should default to nil")
	}
	WithMaxImages(4)(&cfg)
	if cfg.maxImages == nil || *cfg.maxImages != 4 {
		t.Errorf("maxImages = %v, want 4", cfg.maxImages)
	}
}

// TestOption_LibName verifies WithLibName threads through to the
// resolved config and respects last-write-wins.
func TestOption_LibName(t *testing.T) {
	cfg := clientConfig{}
	if cfg.libName != "" {
		t.Fatalf("libName should start empty")
	}
	WithLibName("litertlm_c_arm64")(&cfg)
	if cfg.libName != "litertlm_c_arm64" {
		t.Errorf("libName = %q", cfg.libName)
	}
	WithLibName("")(&cfg)
	if cfg.libName != "" {
		t.Errorf("empty WithLibName should clear; got %q", cfg.libName)
	}
}

// TestOption_LastWriteWins ensures composing the same option twice
// keeps the last value (per standard functional-options semantics).
func TestOption_LastWriteWins(t *testing.T) {
	cfg := clientConfig{}
	WithBackend("cpu")(&cfg)
	WithBackend("gpu")(&cfg)
	if cfg.backend != "gpu" {
		t.Errorf("backend = %q, want gpu", cfg.backend)
	}
}

// TestOption_OptionalBackends verifies the *string fields toggle
// between unset and set correctly.
func TestOption_OptionalBackends(t *testing.T) {
	cfg := clientConfig{}
	if cfg.visionBackend != nil {
		t.Fatalf("visionBackend should start nil")
	}
	WithVisionBackend("vision-cpu")(&cfg)
	if cfg.visionBackend == nil || *cfg.visionBackend != "vision-cpu" {
		t.Errorf("visionBackend = %v", cfg.visionBackend)
	}
	WithVisionBackend("")(&cfg)
	if cfg.visionBackend != nil {
		t.Errorf("empty string should clear visionBackend; got %v", cfg.visionBackend)
	}
}

// TestOption_Toggles confirms the bool-toggle options leave the
// config field nil when unset, and set true/false correctly when
// invoked.
func TestOption_Toggles(t *testing.T) {
	cfg := clientConfig{}

	if cfg.speculativeDecodingEnabled != nil || cfg.parallelSectionLoading != nil || cfg.benchmarkEnabled != nil {
		t.Fatal("toggles should default to nil")
	}

	WithSpeculativeDecodingEnabled(true)(&cfg)
	if cfg.speculativeDecodingEnabled == nil || !*cfg.speculativeDecodingEnabled {
		t.Errorf("speculativeDecodingEnabled = %v", cfg.speculativeDecodingEnabled)
	}

	WithParallelSectionLoading(false)(&cfg)
	if cfg.parallelSectionLoading == nil || *cfg.parallelSectionLoading {
		t.Errorf("parallelSectionLoading = %v", cfg.parallelSectionLoading)
	}

	WithBenchmarkEnabled()(&cfg)
	if cfg.benchmarkEnabled == nil || !*cfg.benchmarkEnabled {
		t.Errorf("benchmarkEnabled = %v", cfg.benchmarkEnabled)
	}
}

// TestOption_DefaultSampler captures by value, so later mutations to
// the caller's struct don't bleed into the Client.
func TestOption_DefaultSampler(t *testing.T) {
	cfg := clientConfig{}
	p := SamplerParams{Type: SamplerGreedy, TopK: 1, Temperature: 0.5}
	WithDefaultSampler(p)(&cfg)
	if cfg.defaultSampler == nil {
		t.Fatal("defaultSampler should be populated")
	}
	if cfg.defaultSampler.Temperature != 0.5 {
		t.Errorf("Temperature = %v", cfg.defaultSampler.Temperature)
	}
	// Mutate caller's struct; client copy must be unaffected.
	p.Temperature = 1.0
	if cfg.defaultSampler.Temperature != 0.5 {
		t.Errorf("expected client copy isolated from caller mutation")
	}
}

// TestRuntimeOption_Composition checks per-call options.
func TestRuntimeOption_Composition(t *testing.T) {
	g := runtimeConfig{}
	WithMaxOutputTokens(256)(&g)
	if g.maxOutputTokens != 256 {
		t.Errorf("maxOutputTokens = %d", g.maxOutputTokens)
	}
	WithSampler(SamplerParams{Type: SamplerTopP, TopP: 0.9})(&g)
	if g.sampler == nil || g.sampler.TopP != 0.9 {
		t.Errorf("sampler = %v", g.sampler)
	}
	WithVisualTokenBudget(512)(&g)
	if g.visualTokenBudget == nil || *g.visualTokenBudget != 512 {
		t.Errorf("visualTokenBudget = %v", g.visualTokenBudget)
	}
}

// TestBuildOptionalArgs_UnsetReturnsZero verifies that with no Chat-side
// knobs set, no C handle is materialized.
func TestBuildOptionalArgs_UnsetReturnsZero(t *testing.T) {
	opts, err := buildOptionalArgs(runtimeConfig{})
	if err != nil {
		t.Fatalf("buildOptionalArgs: %v", err)
	}
	if opts != 0 {
		t.Errorf("opts = %v, want OptionalArgs(0) when no knobs set", opts)
	}
}

func TestBuildOptionalArgs_WithMaxOutputTokens(t *testing.T) {
	if !rt.isRealLibraryLoaded() {
		t.Skip("skipping test requiring real library")
	}
	cfg := runtimeConfig{maxOutputTokens: 128}
	opts, err := buildOptionalArgs(cfg)
	if err != nil {
		t.Fatalf("buildOptionalArgs: %v", err)
	}
	defer opts.Delete()
	if opts == 0 {
		t.Fatal("expected non-zero OptionalArgs when maxOutputTokens is set")
	}
}

func TestBuildOptionalArgs_WithBudgetAndMaxTokens(t *testing.T) {
	if !rt.isRealLibraryLoaded() {
		t.Skip("skipping test requiring real library")
	}
	vtb := 256
	cfg := runtimeConfig{
		visualTokenBudget: &vtb,
		maxOutputTokens:   128,
	}
	opts, err := buildOptionalArgs(cfg)
	if err != nil {
		t.Fatalf("buildOptionalArgs: %v", err)
	}
	defer opts.Delete()
	if opts == 0 {
		t.Fatal("expected non-zero OptionalArgs when visualTokenBudget and maxOutputTokens are set")
	}
}

// TestDiagnoseLoadError verifies that diagnoseLoadError correctly wraps
// resource/engine preparation failures and leaves other errors unmodified.
func TestDiagnoseLoadError(t *testing.T) {
	tests := []struct {
		name          string
		err           error
		expectContain string
	}{
		{
			name:          "failed to prepare error on GPU",
			err:           fmt.Errorf("some internal error: failed to prepare model"),
			expectContain: "GPU memory allocation issue, such as the 2 GB per-allocation limit",
		},
		{
			name:          "CError ErrResourceExhausted",
			err:           &CError{Op: "engine_create", Code: StatusResourceExhausted, Message: "out of VRAM"},
			expectContain: "GPU memory allocation issue, such as the 2 GB per-allocation limit",
		},
		{
			name:          "generic access denied is unmodified",
			err:           fmt.Errorf("Access is denied"),
			expectContain: "litertlm: New: Access is denied",
		},
		{
			name:          "unrelated error",
			err:           fmt.Errorf("file not found"),
			expectContain: "litertlm: New: file not found",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := diagnoseLoadError(tc.err)
			if got == nil {
				t.Fatal("expected non-nil error")
			}
			if !strings.Contains(got.Error(), tc.expectContain) {
				t.Errorf("diagnoseLoadError(%q) = %q, want it to contain %q", tc.err.Error(), got.Error(), tc.expectContain)
			}
		})
	}
}

// TestOption_NewV014Options threads threading and LoRA configurations.
func TestOption_NewV014Options(t *testing.T) {
	cfg := clientConfig{}

	if cfg.modelFD != nil || cfg.numThreads != nil || cfg.audioNumThreads != nil || cfg.loraRank != nil || cfg.audioLoraRank != nil {
		t.Fatal("new options should default to nil")
	}

	WithModelFD(10)(&cfg)
	if cfg.modelFD == nil || *cfg.modelFD != 10 {
		t.Errorf("modelFD = %v, want 10", cfg.modelFD)
	}

	WithNumThreads(4)(&cfg)
	if cfg.numThreads == nil || *cfg.numThreads != 4 {
		t.Errorf("numThreads = %v, want 4", cfg.numThreads)
	}

	WithAudioNumThreads(2)(&cfg)
	if cfg.audioNumThreads == nil || *cfg.audioNumThreads != 2 {
		t.Errorf("audioNumThreads = %v, want 2", cfg.audioNumThreads)
	}

	WithLoRARank(8)(&cfg)
	if cfg.loraRank == nil || *cfg.loraRank != 8 {
		t.Errorf("loraRank = %v, want 8", cfg.loraRank)
	}

	loraRanks := []int{8, 16}
	WithSupportedLoRARanks(loraRanks)(&cfg)
	loraRanks[0] = 999
	if len(cfg.supportedLoraRanks) != 2 || cfg.supportedLoraRanks[0] != 8 || cfg.supportedLoraRanks[1] != 16 {
		t.Errorf("supportedLoraRanks = %v, want [8, 16] (must defensively clone caller slice)", cfg.supportedLoraRanks)
	}

	WithAudioLoRARank(4)(&cfg)
	if cfg.audioLoraRank == nil || *cfg.audioLoraRank != 4 {
		t.Errorf("audioLoraRank = %v, want 4", cfg.audioLoraRank)
	}

	audioRanks := []int{4, 8}
	WithSupportedAudioLoRARanks(audioRanks)(&cfg)
	audioRanks[0] = 999
	if len(cfg.supportedAudioLoraRanks) != 2 || cfg.supportedAudioLoraRanks[0] != 4 || cfg.supportedAudioLoraRanks[1] != 8 {
		t.Errorf("supportedAudioLoraRanks = %v, want [4, 8] (must defensively clone caller slice)", cfg.supportedAudioLoraRanks)
	}
}

// TestOption_BackendAliases verifies that WithBackend accepts aliases like "apple", "metal", and "ynnpack".
func TestOption_BackendAliases(t *testing.T) {
	cfg := clientConfig{}
	WithBackend("apple")(&cfg)
	if cfg.backend != "apple" {
		t.Errorf("backend = %q, want apple", cfg.backend)
	}

	WithBackend("metal")(&cfg)
	if cfg.backend != "metal" {
		t.Errorf("backend = %q, want metal", cfg.backend)
	}

	WithBackend("ynnpack")(&cfg)
	if cfg.backend != "ynnpack" {
		t.Errorf("backend = %q, want ynnpack", cfg.backend)
	}
}

// TestTranslateBackend verifies backend alias mappings for C-API invocation.
func TestTranslateBackend(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"apple", "gpu"},
		{"metal", "gpu"},
		{"ynnpack", "cpu"},
		{"cpu", "cpu"},
		{"gpu", "gpu"},
		{"npu", "npu"},
	}

	for _, tc := range tests {
		got := translateBackend(tc.in)
		if got != tc.want {
			t.Errorf("translateBackend(%q) = %q, want %q", tc.in, got, tc.want)
		}

		inVal := tc.in
		gotPtr := translateBackendPtr(&inVal)
		if gotPtr == nil || *gotPtr != tc.want {
			t.Errorf("translateBackendPtr(%q) = %v, want %q", tc.in, gotPtr, tc.want)
		}
	}

	if translateBackendPtr(nil) != nil {
		t.Error("translateBackendPtr(nil) should return nil")
	}
}

func TestOption_WithRetriesNegativeClamped(t *testing.T) {
	cfg := resolveRuntimeConfig([]RuntimeOption{WithRetries(-5), nil})
	if cfg.retries != 0 {
		t.Errorf("WithRetries(-5) = %d, want 0", cfg.retries)
	}
}

func TestNew_RejectsEmbeddingOnlyOptions(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		opt  Option
	}{
		{"vision dispatch", WithVisionDispatchLibDir("/v")},
		{"audio dispatch", WithAudioDispatchLibDir("/a")},
		{"max input length", WithMaxInputLength(128)},
		{"min input length", WithMinInputLength(16)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := New(ctx, WithModel("m.litertlm"), tc.opt)
			if !errors.Is(err, ErrInvalidArgument) {
				t.Errorf("New(%s) err = %v, want ErrInvalidArgument", tc.name, err)
			}
		})
	}
}

func TestNew_WithModelEmptyFallsBackToEnv(t *testing.T) {
	t.Setenv(envModel, "from-env.litertlm")
	t.Setenv(envLib, "")
	_, err := New(context.Background(), WithLib(t.TempDir()), WithModel(""))
	if err == nil {
		t.Fatal("expected library load error")
	}
	if strings.Contains(err.Error(), "model path or raw file descriptor required") {
		t.Errorf("WithModel(\"\") cleared env fallback instead of restoring LITERTLM_MODEL: %v", err)
	}
}

func TestMarshalBackendPtrs_EmptyReturnsNil(t *testing.T) {
	b, v, a, err := marshalBackendPtrs("", nil, nil)
	if err != nil {
		t.Fatalf("marshalBackendPtrs: %v", err)
	}
	if b != nil || v != nil || a != nil {
		t.Errorf("got (%v, %v, %v), want (nil, nil, nil)", b, v, a)
	}
	if got := translateBackend(""); got != "" {
		t.Errorf("translateBackend(\"\") = %q, want empty", got)
	}
}

func TestDefaultBackend_RequiresCAPI120(t *testing.T) {
	withStubAPIVersion(t, 1, 1, 0)

	if _, err := NewEngineSettings("m.litertlm", "", nil, nil); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("NewEngineSettings(\"\") err = %v, want ErrUnimplemented on 1.1.0", err)
	}
	if _, err := NewEngineSettingsFromFD(3, "", nil, nil); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("NewEngineSettingsFromFD(\"\") err = %v, want ErrUnimplemented on 1.1.0", err)
	}
	if _, err := NewEmbeddingEngineSettings("m.litertlm", "", nil, nil); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("NewEmbeddingEngineSettings(\"\") err = %v, want ErrUnimplemented on 1.1.0", err)
	}
}

func TestWithHasPendingMessage_RejectedByOneShotAPIs(t *testing.T) {
	ctx := context.Background()
	c := &Client{}

	if _, err := c.Generate(ctx, "hi", WithHasPendingMessage(true)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("Generate(WithHasPendingMessage(true)) err = %v, want ErrInvalidArgument", err)
	}
	var streamErr error
	for _, err := range c.GenerateStream(ctx, "hi", WithHasPendingMessage(true)) {
		if err != nil {
			streamErr = err
		}
	}
	if !errors.Is(streamErr, ErrInvalidArgument) {
		t.Errorf("GenerateStream(WithHasPendingMessage(true)) err = %v, want ErrInvalidArgument", streamErr)
	}
	type out struct {
		Value string `json:"value"`
	}
	if _, err := GenerateData[out](ctx, c, "hi", WithHasPendingMessage(true)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("GenerateData(WithHasPendingMessage(true)) err = %v, want ErrInvalidArgument", err)
	}
}

func TestOption_AutoModalitiesAndMaxQueueDepth(t *testing.T) {
	// Explicit WithVisionBackend("gpu") before or after WithAutoModalities wins.
	var cfg1 clientConfig
	WithVisionBackend("gpu")(&cfg1)
	WithAutoModalities()(&cfg1)
	if vRaw, vAuto := effectiveModalityBackend(cfg1.visionBackend, cfg1.visionBackendSet, cfg1.autoModalities); vAuto || vRaw == nil || *vRaw != "gpu" {
		t.Errorf("explicit before auto: got (%v, %v), want (gpu, false)", vRaw, vAuto)
	}
	if aRaw, aAuto := effectiveModalityBackend(cfg1.audioBackend, cfg1.audioBackendSet, cfg1.autoModalities); !aAuto || aRaw != nil {
		t.Errorf("unset audio with auto: got (%v, %v), want (nil, true)", aRaw, aAuto)
	}

	var cfg2 clientConfig
	WithAutoModalities()(&cfg2)
	WithVisionBackend("")(&cfg2)
	if vRaw, vAuto := effectiveModalityBackend(cfg2.visionBackend, cfg2.visionBackendSet, cfg2.autoModalities); vAuto || vRaw != nil {
		t.Errorf("explicit empty after auto should disable vision: got (%v, %v), want (nil, false)", vRaw, vAuto)
	}

	var cfg3 clientConfig
	WithVisionBackend("AUTO")(&cfg3)
	if _, vAuto := effectiveModalityBackend(cfg3.visionBackend, cfg3.visionBackendSet, cfg3.autoModalities); !vAuto {
		t.Error(`WithVisionBackend("AUTO") should enable auto resolution`)
	}

	// WithModelFD + auto modality backend rejected with ErrInvalidArgument.
	ctx := context.Background()
	t.Setenv(envModel, "")
	if _, err := New(ctx, WithModelFD(3), WithAutoModalities()); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(WithModelFD, WithAutoModalities) err = %v, want ErrInvalidArgument", err)
	}
	if _, err := New(ctx, WithModelFD(3), WithVisionBackend("auto")); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(WithModelFD, WithVisionBackend(auto)) err = %v, want ErrInvalidArgument", err)
	}
	if _, err := New(ctx, WithModel("m.litertlm"), WithMaxQueueDepth(-1)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(WithMaxQueueDepth(-1)) err = %v, want ErrInvalidArgument", err)
	}
}

func TestResolveAutoModalityBackend(t *testing.T) {
	caps := &ModelCapabilities{
		SupportedModalities: []Modality{ModalityText, ModalityVision, ModalityAudio},
		ModalityBackends: map[Modality][]BackendType{
			ModalityVision: {BackendTypeCPU, BackendTypeGPU},
			ModalityAudio:  {BackendTypeCPU},
		},
	}
	gpuOnly := &ModelCapabilities{
		SupportedModalities: []Modality{ModalityText, ModalityVision},
		ModalityBackends: map[Modality][]BackendType{
			ModalityVision: {BackendTypeGPU},
		},
	}
	emptyBackends := &ModelCapabilities{
		SupportedModalities: []Modality{ModalityText, ModalityVision},
	}

	cases := []struct {
		name string
		caps *ModelCapabilities
		mod  Modality
		main string
		want string // "" means nil
	}{
		{"nil caps", nil, ModalityVision, "cpu", ""},
		{"unsupported modality", caps, ModalityVideo, "cpu", ""},
		{"main gpu matched", caps, ModalityVision, "gpu", "gpu"},
		{"main metal matched", caps, ModalityVision, "metal", "gpu"},
		{"main gpu unsupported falls back cpu", caps, ModalityAudio, "gpu", "cpu"},
		{"empty main defaults cpu", caps, ModalityVision, "", "cpu"},
		{"gpu only falls back gpu", gpuOnly, ModalityVision, "cpu", "gpu"},
		{"empty backends defaults cpu", emptyBackends, ModalityVision, "gpu", "cpu"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveAutoModalityBackend(tc.caps, tc.mod, tc.main)
			if tc.want == "" {
				if got != nil {
					t.Errorf("got %q, want nil", *got)
				}
				return
			}
			if got == nil || *got != tc.want {
				t.Errorf("got %v, want %q", got, tc.want)
			}
		})
	}
}

func TestClient_CapabilitiesReturnsCachedClone(t *testing.T) {
	c := &Client{
		cfg: clientConfig{modelPath: "virtual.litertlm"},
		caps: &ModelCapabilities{
			Path:                "virtual.litertlm",
			SupportedModalities: []Modality{ModalityText, ModalityVision},
			ModalityBackends: map[Modality][]BackendType{
				ModalityVision: {BackendTypeCPU, BackendTypeGPU},
			},
		},
	}
	got1, err := c.Capabilities()
	if err != nil {
		t.Fatalf("Capabilities 1: %v", err)
	}
	got1.SupportedModalities[0] = ModalityVideo
	got1.ModalityBackends[ModalityVision][0] = BackendTypeNPU
	delete(got1.ModalityBackends, ModalityVision)

	got2, err := c.Capabilities()
	if err != nil {
		t.Fatalf("Capabilities 2: %v", err)
	}
	if got2.SupportedModalities[0] != ModalityText {
		t.Errorf("cached SupportedModalities mutated: %v", got2.SupportedModalities)
	}
	if len(got2.ModalityBackends[ModalityVision]) != 2 || got2.ModalityBackends[ModalityVision][0] != BackendTypeCPU {
		t.Errorf("cached ModalityBackends mutated: %v", got2.ModalityBackends)
	}
}

func TestV092_KVCacheTypeAndOptionValidation(t *testing.T) {
	if got := KVCacheDefault.String(); got != "Default" {
		t.Errorf("KVCacheDefault.String() = %q", got)
	}
	if got := KVCacheInt8.String(); got != "Int8" {
		t.Errorf("KVCacheInt8.String() = %q", got)
	}
	if got := KVCacheType(42).String(); got != "KVCacheType(42)" {
		t.Errorf("KVCacheType(42).String() = %q", got)
	}

	ctx := context.Background()
	if _, err := New(ctx, WithModel("m.litertlm"), WithMinVisionTokensPerImage(0)); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(WithMinVisionTokensPerImage) err = %v, want ErrInvalidArgument", err)
	}
	if _, err := New(ctx, WithModel("m.litertlm"), WithAppleCoreAIComputeUnit("CPU_ONLY")); !errors.Is(err, ErrInvalidArgument) {
		t.Errorf("New(WithAppleCoreAIComputeUnit) err = %v, want ErrInvalidArgument", err)
	}

	withStubAPIVersion(t, 1, 0, 0)
	if err := EngineSettings(1).SetGPUUseIRModel(true); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("SetGPUUseIRModel on 1.0.0 err = %v, want ErrUnimplemented", err)
	}
	withStubAPIVersion(t, 1, 1, 0)
	if err := EngineSettings(1).SetHeadChunkedAttentionMiB(16); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("SetHeadChunkedAttentionMiB on 1.1.0 err = %v, want ErrUnimplemented", err)
	}
	if err := EngineSettings(1).SetKVCacheType(KVCacheInt8); !errors.Is(err, ErrUnimplemented) {
		t.Errorf("SetKVCacheType on 1.1.0 err = %v, want ErrUnimplemented", err)
	}
}
