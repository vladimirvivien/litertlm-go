package litertlm

import "strconv"

// InputDataType identifies the kind of data in an InputData record.
// Values mirror the `InputDataType` enum in c/engine.h.
type InputDataType int32

const (
	InputText     InputDataType = 0
	InputImage    InputDataType = 1
	InputImageEnd InputDataType = 2
	InputAudio    InputDataType = 3
	InputAudioEnd InputDataType = 4
)

// String returns the human-readable name of the input data type. Unknown values
// render as "InputDataType(<n>)".
func (d InputDataType) String() string {
	switch d {
	case InputText:
		return "Text"
	case InputImage:
		return "Image"
	case InputImageEnd:
		return "ImageEnd"
	case InputAudio:
		return "Audio"
	case InputAudioEnd:
		return "AudioEnd"
	default:
		return "InputDataType(" + strconv.Itoa(int(d)) + ")"
	}
}

// SamplerType mirrors the `Type` enum for LiteRtLmSamplerParams in c/engine.h.
type SamplerType int32

const (
	SamplerTypeUnspecified SamplerType = 0
	SamplerTopK            SamplerType = 1
	SamplerTopP            SamplerType = 2
	SamplerGreedy          SamplerType = 3
)

// String returns the human-readable name of the sampler type. Unknown values
// render as "SamplerType(<n>)".
func (s SamplerType) String() string {
	switch s {
	case SamplerTypeUnspecified:
		return "Unspecified"
	case SamplerTopK:
		return "TopK"
	case SamplerTopP:
		return "TopP"
	case SamplerGreedy:
		return "Greedy"
	default:
		return "SamplerType(" + strconv.Itoa(int(s)) + ")"
	}
}

// LogLevel is the severity floor used by SetMinLogLevel, mirroring
// the levels documented in c/engine.h next to litert_lm_set_min_log_level.
type LogLevel int32

const (
	LogVerbose LogLevel = 0
	LogDebug   LogLevel = 1
	LogInfo    LogLevel = 2
	LogWarning LogLevel = 3
	LogError   LogLevel = 4
	LogFatal   LogLevel = 5
	LogQuiet   LogLevel = 1000
)

// String returns the human-readable name of the level. Unknown values
// render as "LogLevel(<n>)".
func (l LogLevel) String() string {
	switch l {
	case LogVerbose:
		return "Verbose"
	case LogDebug:
		return "Debug"
	case LogInfo:
		return "Info"
	case LogWarning:
		return "Warning"
	case LogError:
		return "Error"
	case LogFatal:
		return "Fatal"
	case LogQuiet:
		return "Quiet"
	default:
		return "LogLevel(" + strconv.Itoa(int(l)) + ")"
	}
}

// Modality identifies input and output modalities supported by LiteRT-LM models.
// Values mirror the `LiteRtLmModality` enum in c/capabilities.h.
type Modality int32

const (
	ModalityText   Modality = 0
	ModalityVision Modality = 1
	ModalityAudio  Modality = 2
	ModalityVideo  Modality = 3
)

// String returns the human-readable name of the modality. Unknown values
// render as "Modality(<n>)".
func (m Modality) String() string {
	switch m {
	case ModalityText:
		return "Text"
	case ModalityVision:
		return "Vision"
	case ModalityAudio:
		return "Audio"
	case ModalityVideo:
		return "Video"
	default:
		return "Modality(" + strconv.Itoa(int(m)) + ")"
	}
}

// SpeculativeDecodingMode mirrors `LiteRtLmSpeculativeDecodingMode` in c/engine.h.
type SpeculativeDecodingMode int32

const (
	SpeculativeDecodingOff      SpeculativeDecodingMode = 0
	SpeculativeDecodingOn       SpeculativeDecodingMode = 1
	SpeculativeDecodingAdaptive SpeculativeDecodingMode = 2
)

// String returns the human-readable name of the speculative decoding mode.
func (m SpeculativeDecodingMode) String() string {
	switch m {
	case SpeculativeDecodingOff:
		return "Off"
	case SpeculativeDecodingOn:
		return "On"
	case SpeculativeDecodingAdaptive:
		return "Adaptive"
	default:
		return "SpeculativeDecodingMode(" + strconv.Itoa(int(m)) + ")"
	}
}

// ConstraintType mirrors `LiteRtLmConstraintType` in c/conversation.h.
type ConstraintType int32

const (
	ConstraintNone       ConstraintType = 0
	ConstraintRegex      ConstraintType = 1
	ConstraintJSONSchema ConstraintType = 2
)

// String returns the human-readable name of the constraint type.
func (c ConstraintType) String() string {
	switch c {
	case ConstraintNone:
		return "None"
	case ConstraintRegex:
		return "Regex"
	case ConstraintJSONSchema:
		return "JsonSchema"
	default:
		return "ConstraintType(" + strconv.Itoa(int(c)) + ")"
	}
}

// ConstraintProviderType mirrors `LiteRtLmConstraintProviderType` in c/conversation.h.
type ConstraintProviderType int32

const (
	ConstraintProviderNone       ConstraintProviderType = 0
	ConstraintProviderLLGuidance ConstraintProviderType = 1
)

// String returns the human-readable name of the constraint provider type.
func (c ConstraintProviderType) String() string {
	switch c {
	case ConstraintProviderNone:
		return "None"
	case ConstraintProviderLLGuidance:
		return "LlGuidance"
	default:
		return "ConstraintProviderType(" + strconv.Itoa(int(c)) + ")"
	}
}

// ModelType mirrors `LiteRtLmModelType` in c/model_info.h.
type ModelType int32

const (
	ModelTypeUnknown   ModelType = 0
	ModelTypeLLM       ModelType = 1
	ModelTypeEmbedding ModelType = 2
)

// String returns the human-readable name of the model type.
func (m ModelType) String() string {
	switch m {
	case ModelTypeUnknown:
		return "Unknown"
	case ModelTypeLLM:
		return "LLM"
	case ModelTypeEmbedding:
		return "Embedding"
	default:
		return "ModelType(" + strconv.Itoa(int(m)) + ")"
	}
}

// BackendType mirrors `LiteRtLmBackendType` in c/model_info.h.
type BackendType int32

const (
	BackendTypeCPU BackendType = 1
	BackendTypeGPU BackendType = 2
	BackendTypeNPU BackendType = 3
)

// String returns the human-readable name of the hardware backend type.
func (b BackendType) String() string {
	switch b {
	case BackendTypeCPU:
		return "CPU"
	case BackendTypeGPU:
		return "GPU"
	case BackendTypeNPU:
		return "NPU"
	default:
		return "BackendType(" + strconv.Itoa(int(b)) + ")"
	}
}

// NPUBrand mirrors `LiteRtLmNpuBrand` in c/model_info.h.
type NPUBrand int32

const (
	NPUBrandUnknown      NPUBrand = 0
	NPUBrandQualcomm     NPUBrand = 1
	NPUBrandGoogleTensor NPUBrand = 2
	NPUBrandMediaTek     NPUBrand = 3
	NPUBrandIntel        NPUBrand = 4
	NPUBrandSamsung      NPUBrand = 5
)

// String returns the human-readable name of the NPU vendor brand.
func (n NPUBrand) String() string {
	switch n {
	case NPUBrandUnknown:
		return "Unknown"
	case NPUBrandQualcomm:
		return "Qualcomm"
	case NPUBrandGoogleTensor:
		return "GoogleTensor"
	case NPUBrandMediaTek:
		return "MediaTek"
	case NPUBrandIntel:
		return "Intel"
	case NPUBrandSamsung:
		return "Samsung"
	default:
		return "NPUBrand(" + strconv.Itoa(int(n)) + ")"
	}
}

// OverflowStrategy mirrors `LiteRtLmInputOverflowStrategy` in c/embedding_engine.h.
type OverflowStrategy int32

const (
	OverflowChunkAndAverage OverflowStrategy = 0
	OverflowTruncate        OverflowStrategy = 1
	OverflowError           OverflowStrategy = 2
)

// String returns the human-readable name of the input overflow strategy.
func (o OverflowStrategy) String() string {
	switch o {
	case OverflowChunkAndAverage:
		return "ChunkAndAverage"
	case OverflowTruncate:
		return "Truncate"
	case OverflowError:
		return "Error"
	default:
		return "OverflowStrategy(" + strconv.Itoa(int(o)) + ")"
	}
}

// KVCacheType mirrors `LiteRtLmKvCacheType` in c/experimental.h.
type KVCacheType int32

const (
	KVCacheDefault KVCacheType = 0
	KVCacheInt8    KVCacheType = 1
)

// String returns the human-readable name of the KV cache type.
func (k KVCacheType) String() string {
	switch k {
	case KVCacheDefault:
		return "Default"
	case KVCacheInt8:
		return "Int8"
	default:
		return "KVCacheType(" + strconv.Itoa(int(k)) + ")"
	}
}

// DecisionAnswerType mirrors `LiteRtLmDecisionAnswerType` in c/decision_engine.h
// (experimental C API 1.2.0+). New values may be added in later runtime
// releases; callers must handle unknown values.
type DecisionAnswerType int32

const (
	DecisionAnswerNoul   DecisionAnswerType = 0
	DecisionAnswerChoice DecisionAnswerType = 1
	DecisionAnswerScore  DecisionAnswerType = 2
)

// String returns the human-readable name of the decision answer type.
func (t DecisionAnswerType) String() string {
	switch t {
	case DecisionAnswerNoul:
		return "Noul"
	case DecisionAnswerChoice:
		return "Choice"
	case DecisionAnswerScore:
		return "Score"
	default:
		return "DecisionAnswerType(" + strconv.Itoa(int(t)) + ")"
	}
}
