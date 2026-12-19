package litertlm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
)

const (
	defaultBackend   = "cpu"
	defaultMaxTokens = 4096
)

const (
	envLib   = "LITERTLM_LIB"
	envModel = "LITERTLM_MODEL"
)

// Client is a high-level handle that wraps a loaded library, an
// EngineSettings, and an Engine. Reuse a single Client for the life of
// the process; create one per process per model.
type Client struct {
	cfg      clientConfig
	settings EngineSettings
	engine   Engine
	gate     *boundedGate

	mu     sync.RWMutex
	closed bool

	capsMu sync.Mutex
	caps   *ModelCapabilities

	decisionMu     sync.Mutex
	decisionEngine DecisionEngine

	toolsMu      sync.Mutex
	tools        map[string]ToolDefinition       // populated by RegisterTool & capture tools
	captureTools map[reflect.Type]ToolDefinition // populated by getOrSynthesizeCaptureTool
}

// New loads the LiteRT-LM library, applies the supplied Options, and
// constructs an Engine. Close must be called when done.
func New(ctx context.Context, opts ...Option) (*Client, error) {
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
		return nil, fmt.Errorf("litertlm: New: configuration error: %w", cfg.err)
	}
	cfg.libPath = cmp.Or(cfg.libPath, os.Getenv(envLib))
	cfg.modelPath = cmp.Or(cfg.modelPath, os.Getenv(envModel))

	if err := validateClientConfig(&cfg); err != nil {
		return nil, err
	}

	if cfg.modelPath == "" && cfg.modelFD == nil {
		return nil, fmt.Errorf("litertlm: New: model path or raw file descriptor required")
	}

	return runCancellable(ctx,
		func() (*Client, error) { return buildClient(cfg) },
		func(c *Client) { _ = c.Close() },
	)
}

func validateClientConfig(cfg *clientConfig) error {
	return validateEngineClientConfig("New", cfg)
}

func validateEngineClientConfig(caller string, cfg *clientConfig) error {
	if cfg.enableDebugger != nil && *cfg.enableDebugger {
		dir := strings.TrimSpace(cfg.cacheDir)
		if dir == "" || dir == ":memory" || dir == ":nocache" {
			return fmt.Errorf("litertlm: %s: WithDebuggerEnabled(true) requires a writable disk WithCacheDir (got %q): %w", caller, cfg.cacheDir, ErrInvalidArgument)
		}
	}
	switch {
	case cfg.maxQueueDepth != nil && *cfg.maxQueueDepth < 0:
		return fmt.Errorf("litertlm: %s: %w: WithMaxQueueDepth must be >= 0 (got %d)", caller, ErrInvalidArgument, *cfg.maxQueueDepth)
	case needsAutoModalities(cfg) && cfg.modelPath == "":
		return fmt.Errorf("litertlm: %s: %w: WithAutoModalities / \"auto\" modality backend requires a file path model source", caller, ErrInvalidArgument)
	case cfg.visionDispatchLibDir != "":
		return fmt.Errorf("litertlm: %s: %w: WithVisionDispatchLibDir is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	case cfg.audioDispatchLibDir != "":
		return fmt.Errorf("litertlm: %s: %w: WithAudioDispatchLibDir is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	case cfg.maxInputLength != nil:
		return fmt.Errorf("litertlm: %s: %w: WithMaxInputLength is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	case cfg.minInputLength != nil:
		return fmt.Errorf("litertlm: %s: %w: WithMinInputLength is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	case cfg.minVisionTokensPerImage != nil:
		return fmt.Errorf("litertlm: %s: %w: WithMinVisionTokensPerImage is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	case cfg.appleCoreAIComputeUnit != "":
		return fmt.Errorf("litertlm: %s: %w: WithAppleCoreAIComputeUnit is only supported by NewEmbeddingClient", caller, ErrInvalidArgument)
	}
	return nil
}

func buildClient(cfg clientConfig) (*Client, error) {
	cAPIBackend := translateBackend(cfg.backend)

	if err := Load(cfg.libPath, cAPIBackend, cfg.libName); err != nil {
		return nil, fmt.Errorf("litertlm: New: %w", err)
	}

	cAPIVision, cAPIAudio, caps, err := resolveClientModalities(&cfg, cAPIBackend)
	if err != nil {
		return nil, fmt.Errorf("litertlm: New: %w", err)
	}

	var settings EngineSettings
	if cfg.modelFD != nil {
		settings, err = NewEngineSettingsFromFD(*cfg.modelFD, cAPIBackend, cAPIVision, cAPIAudio)
	} else {
		settings, err = NewEngineSettings(cfg.modelPath, cAPIBackend, cAPIVision, cAPIAudio)
	}
	if err != nil {
		return nil, fmt.Errorf("litertlm: New: %w", err)
	}
	if err = applySettings(settings, &cfg); err != nil {
		settings.Delete()
		return nil, fmt.Errorf("litertlm: New: %w", err)
	}

	engine, err := NewEngine(settings)
	if err != nil {
		settings.Delete()
		return nil, diagnoseLoadError(err)
	}

	return &Client{
		cfg:      cfg,
		settings: settings,
		engine:   engine,
		gate:     newBoundedGate(cfg.maxQueueDepth),
		caps:     caps,
	}, nil
}

func applySettings(s EngineSettings, cfg *clientConfig) error {
	if cfg.maxTokens > 0 {
		if err := s.SetMaxNumTokens(cfg.maxTokens); err != nil {
			return err
		}
	}
	if cfg.cacheDir != "" {
		if err := s.SetCacheDir(cfg.cacheDir); err != nil {
			return err
		}
	}
	if cfg.activationDataType != nil {
		if err := s.SetActivationDataType(*cfg.activationDataType); err != nil {
			return err
		}
	}
	if cfg.prefillChunkSize != nil {
		if err := s.SetPrefillChunkSize(*cfg.prefillChunkSize); err != nil {
			return err
		}
	}
	if cfg.speculativeDecoding != nil {
		if err := s.SetSpeculativeDecodingConfig(*cfg.speculativeDecoding); err != nil {
			return err
		}
	} else if cfg.speculativeDecodingEnabled != nil {
		if err := s.SetEnableSpeculativeDecoding(*cfg.speculativeDecodingEnabled); err != nil {
			return err
		}
	}
	if cfg.enableYNNPACK != nil {
		if err := s.SetEnableYNNPACK(*cfg.enableYNNPACK); err != nil {
			return err
		}
	} else if cfg.backend == "ynnpack" {
		if err := s.SetEnableYNNPACK(true); err != nil {
			return err
		}
	}
	if cfg.maxVisionTokensPerImage != nil {
		if err := s.SetMaxVisionTokensPerImage(*cfg.maxVisionTokensPerImage); err != nil {
			return err
		}
	}
	if cfg.metalResidencySet != nil {
		if err := s.SetGPUEnableMetalResidencySet(*cfg.metalResidencySet); err != nil {
			return err
		}
	}
	if cfg.gpuDecodeStepsPerSync != nil {
		if err := s.SetGPUDecodeStepsPerSync(*cfg.gpuDecodeStepsPerSync); err != nil {
			return err
		}
	}
	if cfg.gpuWaitForWeightUploads != nil {
		if err := s.SetGPUWaitForWeightUploads(*cfg.gpuWaitForWeightUploads); err != nil {
			return err
		}
	}
	if cfg.gpuUseIRModel != nil {
		if err := s.SetGPUUseIRModel(*cfg.gpuUseIRModel); err != nil {
			return err
		}
	}
	if cfg.headChunkedAttentionMiB != nil {
		if err := s.SetHeadChunkedAttentionMiB(*cfg.headChunkedAttentionMiB); err != nil {
			return err
		}
	}
	if cfg.kvCacheType != nil {
		if err := s.SetKVCacheType(*cfg.kvCacheType); err != nil {
			return err
		}
	}
	if cfg.useRingbuffersLocalAttn != nil {
		if err := s.SetUseRingbuffersLocalAttention(*cfg.useRingbuffersLocalAttn); err != nil {
			return err
		}
	}
	if cfg.singleThreadedExecution != nil {
		if err := s.SetSingleThreadedExecution(*cfg.singleThreadedExecution); err != nil {
			return err
		}
	}
	if cfg.enableDebugger != nil {
		if err := s.SetEnableDebugger(*cfg.enableDebugger); err != nil {
			return err
		}
	}
	if len(cfg.selectedSignatures) > 0 {
		if err := s.SetSelectedSignatures(cfg.selectedSignatures); err != nil {
			return err
		}
	}
	if cfg.benchmarkEnabled != nil && *cfg.benchmarkEnabled {
		if err := s.EnableBenchmark(); err != nil {
			return err
		}
	}
	if cfg.parallelSectionLoading != nil {
		if err := s.SetParallelFileSectionLoading(*cfg.parallelSectionLoading); err != nil {
			return err
		}
	}
	if cfg.dispatchLibDir != "" {
		if err := s.SetLitertDispatchLibDir(cfg.dispatchLibDir); err != nil {
			return err
		}
	}
	if cfg.maxImages != nil {
		if err := s.SetMaxNumImages(*cfg.maxImages); err != nil {
			return err
		}
	}
	if cfg.numThreads != nil {
		if err := s.SetNumThreads(*cfg.numThreads); err != nil {
			return err
		}
	}
	if cfg.audioNumThreads != nil {
		if err := s.SetAudioNumThreads(*cfg.audioNumThreads); err != nil {
			return err
		}
	}
	if cfg.loraRank != nil {
		if err := s.SetLoRARank(*cfg.loraRank); err != nil {
			return err
		}
	}
	if len(cfg.supportedLoraRanks) > 0 {
		if err := s.SetSupportedLoRARanks(cfg.supportedLoraRanks); err != nil {
			return err
		}
	}
	if cfg.audioLoraRank != nil {
		if err := s.SetAudioLoRARank(*cfg.audioLoraRank); err != nil {
			return err
		}
	}
	if len(cfg.supportedAudioLoraRanks) > 0 {
		if err := s.SetSupportedAudioLoRARanks(cfg.supportedAudioLoraRanks); err != nil {
			return err
		}
	}
	return nil
}

// Close releases the engine and engine-settings handles. Safe to call multiple times.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	c.closed = true
	// Destroy any child DecisionEngine strictly before the parent Engine.
	// c.mu.Lock already excludes all c.withEngine callers, so c.decisionMu
	// is not acquired here.
	if c.decisionEngine != 0 {
		c.decisionEngine.Delete()
		c.decisionEngine = 0
	}
	c.engine.Delete()
	c.settings.Delete()
	c.engine = 0
	c.settings = 0
	return nil
}

func (c *Client) acquireGate(ctx context.Context) (func(), error) {
	if c == nil {
		return func() {}, nil
	}
	return c.gate.acquire(ctx)
}

func (c *Client) withEngine(fn func(Engine) error) error {
	if c == nil {
		return fmt.Errorf("litertlm: Client is nil")
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.closed {
		return fmt.Errorf("litertlm: Client is closed")
	}
	return fn(c.engine)
}

// Engine returns the underlying Engine handle for advanced use cases.
// Do not call Delete on it; returns 0 if nil or closed.
func (c *Client) Engine() Engine {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.engine
}

// Settings returns the underlying EngineSettings handle.
// Do not call Delete on it; returns 0 if nil or closed.
func (c *Client) Settings() EngineSettings {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.settings
}

// Tokenize returns the token IDs the model's tokenizer produces for text.
func (c *Client) Tokenize(text string) ([]int32, error) {
	var tokens []int32
	if err := c.withEngine(func(engine Engine) error {
		var err error
		tokens, err = engine.Tokenize(text)
		return err
	}); err != nil {
		return nil, err
	}
	return tokens, nil
}

// TokenLength returns the token count of text.
func (c *Client) TokenLength(text string) (int, error) {
	var n int
	if err := c.withEngine(func(engine Engine) error {
		var err error
		n, err = engine.TokenCount(text)
		return err
	}); err != nil {
		return 0, err
	}
	return n, nil
}

// Capabilities returns a defensive copy of the model capabilities and metadata
// for the client's model file. The snapshot is cached on the client (populated
// at open time when WithAutoModalities or "auto" modality backends are used,
// or lazily on the first Capabilities call).
func (c *Client) Capabilities() (*ModelCapabilities, error) {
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

func resolveRuntimeConfig(opts []RuntimeOption) runtimeConfig {
	cfg := runtimeConfig{}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

func diagnoseLoadError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrResourceExhausted) || strings.Contains(err.Error(), "failed to prepare") {
		return fmt.Errorf("litertlm: New: %w (this may indicate a GPU memory allocation issue, such as the 2 GB per-allocation limit on the WebGPU/D3D12 delegate, or insufficient VRAM; consider running on CPU or using a smaller model)", err)
	}
	return fmt.Errorf("litertlm: New: %w", err)
}

func (c *Client) singleThreaded() bool {
	return c.cfg.singleThreadedExecution != nil && *c.cfg.singleThreadedExecution
}

func translateBackend(b string) string {
	if b == "apple" || b == "metal" {
		return "gpu"
	}
	if b == "ynnpack" {
		return "cpu"
	}
	return b
}

func translateBackendPtr(b *string) *string {
	if b == nil {
		return nil
	}
	return new(translateBackend(*b))
}

func effectiveModalityBackend(explicit *string, explicitSet, auto bool) (backend *string, isAuto bool) {
	if explicitSet {
		if explicit == nil {
			return nil, false
		}
		if strings.EqualFold(*explicit, "auto") {
			return nil, true
		}
		return explicit, false
	}
	if auto {
		return nil, true
	}
	return nil, false
}

func needsAutoModalities(cfg *clientConfig) bool {
	_, visionAuto := effectiveModalityBackend(cfg.visionBackend, cfg.visionBackendSet, cfg.autoModalities)
	_, audioAuto := effectiveModalityBackend(cfg.audioBackend, cfg.audioBackendSet, cfg.autoModalities)
	return visionAuto || audioAuto
}

func backendTypeString(bt BackendType) string {
	switch bt {
	case BackendTypeCPU:
		return "cpu"
	case BackendTypeGPU:
		return "gpu"
	case BackendTypeNPU:
		return "npu"
	default:
		return ""
	}
}

func resolveAutoModalityBackend(caps *ModelCapabilities, m Modality, mainBackend string) *string {
	if caps == nil || !caps.SupportsModality(m) {
		return nil
	}
	supported := caps.ModalityBackends[m]
	want := translateBackend(mainBackend)
	if want != "" {
		for _, bt := range supported {
			if backendTypeString(bt) == want {
				return new(want)
			}
		}
	}
	if len(supported) == 0 || slices.Contains(supported, BackendTypeCPU) {
		return new("cpu")
	}
	if s := backendTypeString(supported[0]); s != "" {
		return new(s)
	}
	return new("cpu")
}

func resolveClientModalities(cfg *clientConfig, cAPIBackend string) (vision, audio *string, caps *ModelCapabilities, err error) {
	visionRaw, visionAuto := effectiveModalityBackend(cfg.visionBackend, cfg.visionBackendSet, cfg.autoModalities)
	audioRaw, audioAuto := effectiveModalityBackend(cfg.audioBackend, cfg.audioBackendSet, cfg.autoModalities)
	vision = translateBackendPtr(visionRaw)
	audio = translateBackendPtr(audioRaw)
	if !visionAuto && !audioAuto {
		return vision, audio, nil, nil
	}
	caps, err = inspectModelLoaded(cfg.modelPath)
	if err != nil {
		return nil, nil, nil, err
	}
	if visionAuto {
		vision = resolveAutoModalityBackend(caps, ModalityVision, cAPIBackend)
	}
	if audioAuto {
		audio = resolveAutoModalityBackend(caps, ModalityAudio, cAPIBackend)
	}
	return vision, audio, caps, nil
}
