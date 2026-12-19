package litertlm

import "slices"

// Option configures a Client at New time.
type Option func(*clientConfig)

// RuntimeOption tunes a single inference call without rebuilding the
// Client. Apply via the variadic opts parameter on Client.Generate*,
// GenerateData / GenerateDataMulti, and Chat.Send*.
type RuntimeOption func(*runtimeConfig)

type clientConfig struct {
	libPath          string
	libName          string
	modelPath        string
	backend          string
	visionBackend    *string
	visionBackendSet bool
	audioBackend     *string
	audioBackendSet  bool
	autoModalities   bool

	maxTokens          int
	cacheDir           string
	activationDataType *int
	prefillChunkSize   *int

	speculativeDecodingEnabled *bool
	speculativeDecoding        *SpeculativeDecodingConfig
	benchmarkEnabled           *bool
	parallelSectionLoading     *bool
	enableYNNPACK              *bool
	maxVisionTokensPerImage    *int
	minVisionTokensPerImage    *int
	appleCoreAIComputeUnit     string
	metalResidencySet          *bool
	gpuDecodeStepsPerSync      *int
	gpuWaitForWeightUploads    *bool
	gpuUseIRModel              *bool
	headChunkedAttentionMiB    *int
	kvCacheType                *KVCacheType
	useRingbuffersLocalAttn    *bool
	singleThreadedExecution    *bool
	enableDebugger             *bool
	selectedSignatures         []string

	dispatchLibDir       string
	visionDispatchLibDir string
	audioDispatchLibDir  string
	maxInputLength       *int
	minInputLength       *int

	maxImages *int

	defaultSampler *SamplerParams

	maxQueueDepth *int

	modelFD                 *int
	numThreads              *int
	audioNumThreads         *int
	loraRank                *int
	supportedLoraRanks      []int
	audioLoraRank           *int
	supportedAudioLoraRanks []int

	err error
}

type runtimeConfig struct {
	maxOutputTokens int
	sampler         *SamplerParams

	retries           int
	schemaInstruction string

	visualTokenBudget *int

	returnToolRequests bool
	maxConcurrentTools int

	thinking          *ThinkingConfig
	constraintType    ConstraintType
	constraintPattern string
	toolChoice        ToolChoice
	hasPendingMessage bool
	repetitionPenalty *RepetitionPenaltyConfig
	noRepeatNgram     *NoRepeatNgramConfig
	suppressTokens    *SuppressTokensConfig
}

// WithLib sets the directory holding the LiteRT-LM shared libraries.
// Empty string falls back to LITERTLM_LIB, then loader.DefaultPaths.
func WithLib(dir string) Option { return func(c *clientConfig) { c.libPath = dir } }

// WithLibName overrides the main C-API library short-name (default "litert-lm",
// with legacy backend-specific fallback). Empty string falls back to LITERTLM_LIB_NAME.
func WithLibName(name string) Option { return func(c *clientConfig) { c.libName = name } }

// WithModel sets the path to the .litertlm model file. Empty string
// falls back to LITERTLM_MODEL.
func WithModel(path string) Option { return func(c *clientConfig) { c.modelPath = path } }

// WithBackend selects the inference backend ("cpu", "gpu", "npu", "apple",
// "metal", or "ynnpack"). Omitting WithBackend uses "cpu". Passing "" selects
// the engine default backend on LiteRT-LM C API 1.2.0+ (returns
// ErrUnimplemented on earlier versions).
func WithBackend(b string) Option { return func(c *clientConfig) { c.backend = b } }

// WithVisionBackend selects an optional vision backend. Empty explicitly
// leaves the vision executor disabled (overriding WithAutoModalities).
// Passing "auto" (case-insensitive) resolves the vision backend from model
// capabilities when the client opens.
func WithVisionBackend(b string) Option {
	return func(c *clientConfig) {
		c.visionBackendSet = true
		if b == "" {
			c.visionBackend = nil
			return
		}
		c.visionBackend = new(b)
	}
}

// WithAudioBackend selects an optional audio backend. Empty explicitly
// leaves the audio executor disabled (overriding WithAutoModalities).
// Passing "auto" (case-insensitive) resolves the audio backend from model
// capabilities when the client opens.
func WithAudioBackend(b string) Option {
	return func(c *clientConfig) {
		c.audioBackendSet = true
		if b == "" {
			c.audioBackend = nil
			return
		}
		c.audioBackend = new(b)
	}
}

// WithAutoModalities enables any vision or audio input modalities advertised
// by the .litertlm bundle without overriding explicit WithVisionBackend or
// WithAudioBackend options. Equivalent to setting any unset modality backend
// to "auto". Supported by both New and NewEmbeddingClient; requires a file
// path model source.
func WithAutoModalities() Option {
	return func(c *clientConfig) { c.autoModalities = true }
}

// WithMaxTokens caps the engine's total token budget (prompt + output).
func WithMaxTokens(n int) Option { return func(c *clientConfig) { c.maxTokens = n } }

// WithCacheDir points the engine at a directory for artefact caching.
func WithCacheDir(dir string) Option { return func(c *clientConfig) { c.cacheDir = dir } }

// WithActivationDataType selects the activation precision per c/engine.h (0=F32, 1=F16, 2=I16, 3=I8).
func WithActivationDataType(t int) Option {
	return func(c *clientConfig) { c.activationDataType = new(t) }
}

// WithPrefillChunkSize sets the CPU-backend prefill chunk size for dynamic models.
func WithPrefillChunkSize(n int) Option {
	return func(c *clientConfig) { c.prefillChunkSize = new(n) }
}

// WithSpeculativeDecodingEnabled toggles speculative (multi-token prediction) decoding.
func WithSpeculativeDecodingEnabled(on bool) Option {
	return func(c *clientConfig) { c.speculativeDecodingEnabled = new(on) }
}

// WithSpeculativeDecoding configures engine-wide speculative decoding mode and lenience.
func WithSpeculativeDecoding(cfg SpeculativeDecodingConfig) Option {
	return func(c *clientConfig) { c.speculativeDecoding = new(cfg) }
}

// WithYNNPACK toggles YNNPACK CPU delegation before XNNPACK.
func WithYNNPACK(on bool) Option {
	return func(c *clientConfig) { c.enableYNNPACK = new(on) }
}

// WithMaxVisionTokensPerImage caps vision tokens generated per image.
func WithMaxVisionTokensPerImage(n int) Option {
	return func(c *clientConfig) { c.maxVisionTokensPerImage = new(n) }
}

// WithMinVisionTokensPerImage sets the minimum number of vision tokens per image
// for embedding engines (requires LiteRT-LM C API 1.2.0+). Pass 0 to load every
// signature up to the maximum vision tokens per image; negative values unset.
// Only supported by NewEmbeddingClient.
func WithMinVisionTokensPerImage(n int) Option {
	return func(c *clientConfig) { c.minVisionTokensPerImage = new(n) }
}

// WithAppleCoreAIComputeUnit sets the compute unit preferred by the Apple CoreAI
// NPU backend for embedding engines. Returns ErrUnimplemented if the loaded
// library was built without CoreAI support. Only supported by NewEmbeddingClient.
func WithAppleCoreAIComputeUnit(unit string) Option {
	return func(c *clientConfig) { c.appleCoreAIComputeUnit = unit }
}

// WithGPUUseIRModel toggles the experimental IrModel path on the GPU backend
// (requires LiteRT-LM C API 1.1.0+).
func WithGPUUseIRModel(enable bool) Option {
	return func(c *clientConfig) { c.gpuUseIRModel = new(enable) }
}

// WithHeadChunkedAttentionMiB sets the experimental target chunk size in MiB
// for splitting multi-token GQA prefill attention scores on the Artisan GPU
// backend (requires LiteRT-LM C API 1.2.0+). Values < 0 disable, 0 autosizes,
// and > 0 sets the target MiB. Safe no-op on other backends.
func WithHeadChunkedAttentionMiB(mib int) Option {
	return func(c *clientConfig) { c.headChunkedAttentionMiB = new(mib) }
}

// WithKVCacheType selects the experimental KV cache quantization type
// (requires LiteRT-LM C API 1.2.0+). KVCacheInt8 enables dynamic INT8 KV cache
// quantization on supported Artisan GPU models and safely falls back elsewhere.
func WithKVCacheType(t KVCacheType) Option {
	return func(c *clientConfig) { c.kvCacheType = new(t) }
}

// WithMetalResidencySet toggles Metal residency sets on Apple GPU backends.
func WithMetalResidencySet(on bool) Option {
	return func(c *clientConfig) { c.metalResidencySet = new(on) }
}

// WithGPUDecodeStepsPerSync configures decode steps between GPU syncs.
func WithGPUDecodeStepsPerSync(n int) Option {
	return func(c *clientConfig) { c.gpuDecodeStepsPerSync = new(n) }
}

// WithGPUWaitForWeightUploads configures whether GPU initialization waits for weight uploads.
func WithGPUWaitForWeightUploads(on bool) Option {
	return func(c *clientConfig) { c.gpuWaitForWeightUploads = new(on) }
}

// WithRingbuffersLocalAttention toggles ringbuffer KV cache storage for local attention layers.
func WithRingbuffersLocalAttention(on bool) Option {
	return func(c *clientConfig) { c.useRingbuffersLocalAttn = new(on) }
}

// WithSingleThreadedExecution configures caller-driven single-threaded session execution.
func WithSingleThreadedExecution(on bool) Option {
	return func(c *clientConfig) { c.singleThreadedExecution = new(on) }
}

// WithDebuggerEnabled enables the AI Edge Debugger capture traces for engines
// configured with a writable WithCacheDir directory (requires LiteRT-LM C API 1.1.0+).
func WithDebuggerEnabled(on bool) Option {
	return func(c *clientConfig) { c.enableDebugger = new(on) }
}

// WithSelectedSignatures restricts the main executor to the listed model signatures
// (requires LiteRT-LM C API 1.1.0+).
func WithSelectedSignatures(signatures ...string) Option {
	cloned := slices.Clone(signatures)
	return func(c *clientConfig) { c.selectedSignatures = cloned }
}

// WithBenchmarkEnabled turns on benchmark collection.
func WithBenchmarkEnabled() Option {
	return func(c *clientConfig) { c.benchmarkEnabled = new(true) }
}

// WithParallelSectionLoading toggles parallel deserialization of .litertlm sections.
func WithParallelSectionLoading(on bool) Option {
	return func(c *clientConfig) { c.parallelSectionLoading = new(on) }
}

// WithDispatchLibDir sets the LiteRT dispatch library directory for NPU backends.
func WithDispatchLibDir(dir string) Option {
	return func(c *clientConfig) { c.dispatchLibDir = dir }
}

// WithVisionDispatchLibDir sets the LiteRT dispatch library directory for vision NPU backends.
func WithVisionDispatchLibDir(dir string) Option {
	return func(c *clientConfig) { c.visionDispatchLibDir = dir }
}

// WithAudioDispatchLibDir sets the LiteRT dispatch library directory for audio NPU backends.
func WithAudioDispatchLibDir(dir string) Option {
	return func(c *clientConfig) { c.audioDispatchLibDir = dir }
}

// WithMaxInputLength sets the maximum text encoder sequence length for embedding engines.
func WithMaxInputLength(n int) Option {
	return func(c *clientConfig) { c.maxInputLength = new(n) }
}

// WithMinInputLength sets the minimum text encoder sequence length for embedding engines.
func WithMinInputLength(n int) Option {
	return func(c *clientConfig) { c.minInputLength = new(n) }
}

// WithMaxImages caps the number of image inputs per generation for legacy backends.
func WithMaxImages(n int) Option {
	return func(c *clientConfig) { c.maxImages = new(n) }
}

// WithDefaultSampler sets the default sampler parameters for Generate / Chat.
func WithDefaultSampler(p SamplerParams) Option {
	return func(c *clientConfig) { c.defaultSampler = new(p) }
}

// WithMaxQueueDepth caps concurrent waiting inference calls behind the active
// execution slot. Supported by both New and NewEmbeddingClient.
//
// Semantics when configured:
//   - n == 0: fail fast with ErrBusy if an inference call or open Chat is active.
//   - n > 0: permit 1 active call plus up to n waiting callers; additional callers
//     return ErrBusy immediately.
//   - n < 0: rejected with ErrInvalidArgument at client construction time.
//
// Omitting WithMaxQueueDepth disables the queue gate. Because an open Chat
// holds a live Conversation KV cache on the engine, callers enabling
// WithMaxQueueDepth with Chat should keep Chat lifetimes request-scoped and
// call Close promptly.
func WithMaxQueueDepth(n int) Option {
	return func(c *clientConfig) { c.maxQueueDepth = new(n) }
}

// WithModelFD sets the raw file descriptor of the model file to load.
// The engine takes ownership of this file descriptor and closes it when done.
func WithModelFD(fd int) Option {
	return func(c *clientConfig) { c.modelFD = new(fd) }
}

// WithNumThreads sets the number of threads for the CPU backend.
func WithNumThreads(n int) Option {
	return func(c *clientConfig) { c.numThreads = new(n) }
}

// WithAudioNumThreads sets the number of threads for the audio CPU backend.
func WithAudioNumThreads(n int) Option {
	return func(c *clientConfig) { c.audioNumThreads = new(n) }
}

// WithLoRARank sets the LoRA rank for the engine.
func WithLoRARank(rank int) Option {
	return func(c *clientConfig) { c.loraRank = new(rank) }
}

// WithSupportedLoRARanks sets the supported LoRA ranks for the engine.
func WithSupportedLoRARanks(ranks []int) Option {
	cloned := slices.Clone(ranks)
	return func(c *clientConfig) { c.supportedLoraRanks = cloned }
}

// WithAudioLoRARank sets the audio LoRA rank for the engine.
func WithAudioLoRARank(rank int) Option {
	return func(c *clientConfig) { c.audioLoraRank = new(rank) }
}

// WithSupportedAudioLoRARanks sets the supported audio LoRA ranks for the engine.
func WithSupportedAudioLoRARanks(ranks []int) Option {
	cloned := slices.Clone(ranks)
	return func(c *clientConfig) { c.supportedAudioLoraRanks = cloned }
}

// WithMaxOutputTokens caps output tokens for a single generation turn.
// When thinking is enabled, reasoning tokens count against this budget; size
// WithMaxOutputTokens >= thinkingBudget + expectedAnswerTokens to avoid empty
// visible replies.
func WithMaxOutputTokens(n int) RuntimeOption {
	return func(c *runtimeConfig) { c.maxOutputTokens = n }
}

// WithSampler overrides the Client's default sampler for a single generation call.
func WithSampler(p SamplerParams) RuntimeOption {
	return func(c *runtimeConfig) { c.sampler = new(p) }
}

// WithRetries caps the number of retry attempts after a parse failure in GenerateData.
// Negative values are clamped to 0.
func WithRetries(n int) RuntimeOption {
	if n < 0 {
		n = 0
	}
	return func(c *runtimeConfig) { c.retries = n }
}

// WithSchemaInstruction overrides the default schema instruction in GenerateData.
// If s contains "%s", it is replaced with the inferred JSON shape hint;
// otherwise the shape hint is appended on a new line.
func WithSchemaInstruction(s string) RuntimeOption {
	return func(c *runtimeConfig) { c.schemaInstruction = s }
}

// WithVisualTokenBudget caps the vision tokens consumed by a single multimodal Chat turn.
func WithVisualTokenBudget(n int) RuntimeOption {
	return func(c *runtimeConfig) { c.visualTokenBudget = new(n) }
}

// WithReturnToolRequests bypasses the Chat dispatch loop for a single turn.
func WithReturnToolRequests(on bool) RuntimeOption {
	return func(c *runtimeConfig) { c.returnToolRequests = on }
}

// WithMaxConcurrentTools caps concurrent tool handler dispatch per reply.
func WithMaxConcurrentTools(n int) RuntimeOption {
	return func(c *runtimeConfig) { c.maxConcurrentTools = n }
}

// WithTurnThinking overrides the conversation thinking config for a single turn.
func WithTurnThinking(cfg ThinkingConfig) RuntimeOption {
	return func(c *runtimeConfig) { c.thinking = new(cfg) }
}

// WithConstraint applies a grammar constraint (regex or JSON schema) for a single turn.
func WithConstraint(typ ConstraintType, pattern string) RuntimeOption {
	return func(c *runtimeConfig) {
		c.constraintType = typ
		c.constraintPattern = pattern
	}
}

// WithToolChoice configures per-turn tool choice policy under constrained decoding
// (requires LiteRT-LM C API 1.1.0+).
func WithToolChoice(choice ToolChoice) RuntimeOption {
	return func(c *runtimeConfig) { c.toolChoice = choice }
}

// WithHasPendingMessage prefills a Chat turn into the KV cache without running
// decoding when pending is true (requires LiteRT-LM C API 1.2.0+). The turn
// completes with FinishReasonAppended. Rejected by one-shot Client.Generate*
// and GenerateData* calls with ErrInvalidArgument.
func WithHasPendingMessage(pending bool) RuntimeOption {
	return func(c *runtimeConfig) { c.hasPendingMessage = pending }
}

// WithRepetitionPenalty applies multiplicative/subtractive repetition penalties for a single turn.
func WithRepetitionPenalty(cfg RepetitionPenaltyConfig) RuntimeOption {
	return func(c *runtimeConfig) { c.repetitionPenalty = new(cfg) }
}

// WithNoRepeatNgram bans repeating token n-grams for a single turn.
func WithNoRepeatNgram(cfg NoRepeatNgramConfig) RuntimeOption {
	return func(c *runtimeConfig) { c.noRepeatNgram = new(cfg) }
}

// WithSuppressTokens bans the specified token IDs from being sampled for a single turn.
func WithSuppressTokens(tokenIDs ...int32) RuntimeOption {
	cloned := slices.Clone(tokenIDs)
	return func(c *runtimeConfig) {
		c.suppressTokens = &SuppressTokensConfig{TokenIDs: cloned}
	}
}
