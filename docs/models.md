# Supported Models & Scaling Guide

`litertlm-go` supports `.litertlm` model artifacts produced for Google's LiteRT-LM runtime. This document outlines verified model families, parameter scaling requirements (from 1B up to 31B parameters), memory/VRAM allocation guidelines, and configuration options.

---

## 1. Verified Model Architectures (LiteRT-LM v0.21.0 / v0.20.1 / v0.19.1+)

The test battery ([`pkg/litertlm/model_matrix_test.go`](https://github.com/vladimirvivien/litertlm-go/blob/main/pkg/litertlm/model_matrix_test.go)) validates chat generation, tokenization round-trips, and streaming coherence across both CPU and GPU backends.

| Model Family | Target Processors | Parameter Range | CPU Backend | GPU Backend (Metal / WebGPU / D3D12) |
|---|---|:---:|:---:|:---:|
| **Gemma 3** | `gemma3` | 1B, 4B, 12B, 27B | ✅ | ✅ |
| **Gemma 4** | `gemma4` | E2B, E4B, 12B, 26B-A4B | ✅ | ✅ |
| **MedGemma 2** | `gemma4` | E4B (`medgemma-2-e4b-it`, gated HF repo) | ✅ (text, medical images, audio) | — |
| **Gemma 2** | `gemma2` | 2B, 9B, 27B | ✅ | ✅ |
| **Qwen 2.5 / Qwen 3** | `qwen3`, `generic` | 0.5B, 1.5B, 3B, 7B, 14B, 32B | ✅ | ✅ (Single-turn) |
| **Qwen 4** | `qwen4`, `generic` | 35B-A3B (`v0.21.0+`, vision/video) | ✅ | ✅ |
| **Llama 3 / 3.1 / 3.2** | `generic` | 1B, 3B, 8B | ✅ | ✅ |
| **Phi-3.5 / Phi-4** | `generic` | 3.8B, 14B | ✅ | ✅ |
| **SmolLM / SmolLM2** | `generic` | 135M, 360M, 1.7B | ✅ | ✅ |
| **MNN-Pocket** | `generic` | 0.3B (`MNN-Pocket-0.3B_int8_ekv2048`, CI micro-model) | ✅ | — |

### Embedding Models (`ModelTypeEmbedding`)

Standalone embedding artifacts use `litertlm.NewEmbeddingClient` to generate dense vector representations for semantic retrieval and classification across text, vision, and audio. Verify model type and output dimensionality upfront via `InspectModel`.

| Model Identifier | Modalities | Native Dimension | Approximate Size |
|---|---|:---:|:---:|
| `litert-community/embeddinggemma-2-text-270m-litert-lm` | Text | 768 | ~165 MB |
| `litert-community/embeddinggemma-2-text-vision-440m-litert-lm` | Text, Vision | 768 | ~388 MB |
| `litert-community/embeddinggemma-2-740m-litert-lm` | Text, Vision, Audio | 768 | ~485 MB |
| `litert-community/embeddinggemma-biomed-740m-litert-lm` | Clinical Text, Medical Images, Single-Cell (`v0.21.0+`) | 768 | ~485 MB |

See the [Embeddings Guide](embeddings.md) and [Tutorial: Local Multimodal Semantic Search & Zero-Shot Classification](tutorial-semantic-search.md) for runnable workflows.

---

## 2. Parameter Scaling & Memory Allocation Matrix

Model memory consumption during inference consists of two primary components:
1. **Static Weights Footprint**: Base memory required to map and hold model parameters in memory.
2. **Dynamic KV-Cache Footprint**: Working memory allocated during prefill and decoding to hold key/value attention states for the active context window (`maxNumTokens`).

### Memory Requirements by Model Tier

| Tier | Example Models | Quantization | File Size | Minimum RAM (CPU) | Minimum VRAM (GPU) | Recommended Context (`maxNumTokens`) |
|---|---|:---:|:---:|:---:|:---:|:---:|
| **Small / Edge (1B – 4B)** | Gemma 3 1B/4B<br>Gemma 4 E2B/E4B<br>SmolLM 1.7B | `int4`<br>`int8` | 0.8 GB – 2.5 GB<br>1.5 GB – 4.5 GB | 2 GB<br>4 GB | 2 GB – 4 GB | 2,048 – 4,096 |
| **Mid Tier (7B – 9B)** | Gemma 2 9B<br>Llama 3.1 8B<br>Mistral 7B | `int4`<br>`int8` | 4.0 GB – 5.5 GB<br>7.5 GB – 9.5 GB | 6 GB<br>10 GB | 6 GB – 10 GB | 4,096 – 8,192 |
| **Large Tier (12B – 14B)** | Gemma 3 12B<br>Qwen 2.5 14B<br>Phi-4 14B | `int4`<br>`int8` | 6.5 GB – 8.5 GB<br>12.0 GB – 15.0 GB | 10 GB<br>16 GB | 10 GB – 16 GB | 4,096 – 8,192 |
| **Scale Tier (26B – 35B)** | Gemma 4 26B-A4B (GPU)<br>Gemma 2/3 27B<br>Qwen 2.5 32B / Qwen 4 35B-A3B | `int4`<br>`int8` | 14.0 GB – 18.0 GB<br>26.0 GB – 34.0 GB | 20 GB<br>36 GB | 18 GB – 36 GB | 4,096 – 16,384 |

---

## 3. KV-Cache & Context Window Sizing

The dynamic memory allocated for the Key-Value (KV) cache scales linearly with sequence length:

```text
Memory_KV = 2 × layers × kv_heads × head_dim × bytes_per_element × max_tokens
```

### Context Length Recommendations

* **2,048 – 4,096 tokens:** Default for standard chat and single-document tasks. Leaves ample headroom on 8 GB / 16 GB host systems.
* **8,192 – 16,384 tokens:** Appropriate for document summarization and long multi-turn sessions. Ensure host system or GPU has at least 4 GB – 8 GB of memory headroom above base weight size.
* **Autosized Ringbuffers:** On models configured with dynamic ringbuffers in `config.json`, the KV cache expands on-demand rather than pre-allocating the entire `maxNumTokens` window upfront.

---

## 4. Configuration Tuning by Model Scale

### CPU Multi-Threading (`WithNumThreads`)
For models 7B and larger executing on the CPU backend, explicitly configure worker thread count to match physical CPU cores:

```go
client, err := litertlm.New(ctx,
    litertlm.WithModel("gemma3-12b-it-int4.litertlm"),
    litertlm.WithBackend("cpu"),
    litertlm.WithNumThreads(runtime.NumCPU()),
)
```

### Prefill Chunking (`WithPrefillChunkSize`)
When processing long prompts on 12B–31B models on CPU, prefill chunking limits peak memory usage and keeps CPU cache locality high:

```go
client, err := litertlm.New(ctx,
    litertlm.WithModel("gemma3-27b-it-int4.litertlm"),
    litertlm.WithBackend("cpu"),
    litertlm.WithPrefillChunkSize(512), // Process prompt in 512-token chunks
)
```

### Parallel File Loading (`WithParallelSectionLoading`)
For large model files (10 GB – 30 GB), enable parallel section loading to decrease model initialization time:

```go
client, err := litertlm.New(ctx,
    litertlm.WithModel("qwen2.5-32b-int4.litertlm"),
    litertlm.WithParallelSectionLoading(true),
)
```

### Speculative Decoding (`WithSpeculativeDecoding`)
For models bundled with speculative decoding drafters (such as Gemma 4 E4B), configure multi-token draft speculation with `SpeculativeDecodingOff`, `SpeculativeDecodingOn`, or `SpeculativeDecodingAdaptive`:

```go
client, err := litertlm.New(ctx,
    litertlm.WithModel("gemma-4-E4B-it.litertlm"),
    litertlm.WithSpeculativeDecoding(litertlm.SpeculativeDecodingConfig{
        Mode: litertlm.SpeculativeDecodingAdaptive,
    }),
)
```

Leave `Lenience` at `0` for lossless acceptance; nonzero `Lenience` values in `(0, 1]` require a native library exporting `litert_lm_speculative_decoding_config_set_lenience`. See [`examples/speculative/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/speculative).

### YNNPACK & Ringbuffer Local Attention
On supported CPU targets, enable YNNPACK delegation with `WithYNNPACK(true)` (or `WithBackend("ynnpack")`). For models supporting sliding-window/local-attention ringbuffers, pass `WithRingbuffersLocalAttention(true)` to store local attention KV state in ringbuffers.

### Capability Inspection (`InspectModel`)
Query model support flags (`SupportsSpeculativeDecoding`, `SupportsThinking`, `SupportsFunctionCalling`, supported modalities, and default sampler fields) directly from `.litertlm` metadata with `litertlm.InspectModel(path)` before initializing an engine. On `v0.20.0+`, `MaxContextTokens` reflects the LLM metadata default (or `4096`, capped by static graphs) and `IsDynamicContext` is derived directly from the model graph. `SupportsThinking` and `SupportsFunctionCalling` read raw `LlmMetadata` protobuf scalar booleans: `true` guarantees declared support, while `false` may reflect omitted metadata in community `.litertlm` bundles rather than runtime inability. Do not hard-gate runtime features solely on `false`.

When thinking is enabled (`WithThinking` / `WithTurnThinking`), reasoning tokens count against `WithMaxOutputTokens` (and engine `WithMaxTokens`). Size `WithMaxOutputTokens >= thinkingBudget + expectedAnswerTokens` so reasoning does not exhaust the output cap before visible answer text; pass `litertlm.ThinkingBudgetUnlimited` (`-1`) for an uncapped reasoning budget. See [`examples/capabilities/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/capabilities).

### NPU Executor Metadata (`v0.20.0+`)
Starting with LiteRT-LM `v0.20.0`, unset NPU execution flags resolve from `.litertlm` `LlmNpuExecutorMetadata`, and handwritten NPU components default to disabled unless enabled in bundle metadata or runtime flags (except KV-cache updates on ring-buffer models). In `v0.20.1`, `LlmNpuExecutorMetadata` adds opt-in `enable_npu_non_greedy_sampling` and `Conversation` defaults to `SaveContext`/`RestoreContext` ring-buffer rollback on NPU so `WithFilterChannelContentFromKVCache` remains usable on NPU backends.

### GPU Buffer Sizing, Head-Chunked Attention & INT8 KV Cache
On GPU backends using WebGPU / Direct3D 12, individual buffer allocations are subject to driver and API limits (typically ~2 GB per single buffer allocation). 
* Quantized `int4` formats (e.g., Gemma 3 12B/27B `int4`) partition tensor weights into sub-buffers to stay within standard GPU driver limits.
* On LiteRT-LM `v0.21.0` (`C API 1.2.0+`), experimental options `WithGPUUseIRModel(enable)`, `WithHeadChunkedAttentionMiB(mib)` (`< 0` disables, `0` autosizes, `> 0` target MiB), and `WithKVCacheType(KVCacheInt8)` reduce peak intermediate score and KV-cache memory on supported Artisan GPU models and safely fall back elsewhere.
* If a model fails during initialization with `failed to prepare engine`, verify available dedicated VRAM or switch to the CPU backend (`WithBackend("cpu")`).

## 5. Automated Model Downloading (`litertlm.FetchModel`)

`litertlm-go` includes a built-in downloader to automatically download and stage `.litertlm` models from Hugging Face or direct URLs with progress reporting and range-based resumable transfers:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	ctx := context.Background()

	// Download Gemma 3 1B from Hugging Face with progress updates
	modelPath, err := litertlm.FetchModel(ctx, "litert-community/gemma3-1b-it-int4",
		litertlm.WithModelProgress(func(downloaded, total int64, pct float64) {
			if total > 0 {
				fmt.Printf("\rDownloading: %.1f%% (%.1f / %.1f MB)", pct, float64(downloaded)/1e6, float64(total)/1e6)
			}
		}),
	)
	if err != nil {
		log.Fatalf("FetchModel failed: %v", err)
	}
	fmt.Printf("\nModel cached at: %s\n", modelPath)
}
```

Supported identifier formats:
* **Hugging Face Shorthand:** `litert-community/gemma3-1b-it-int4`, `gemma3-1b-it-int4`, or `medgemma-2-e4b-it` (set `HF_TOKEN` for gated repositories such as MedGemma 2)
* **Full Repo + File:** `hf:google/gemma-3-1b-it:model.litertlm`
* **Direct HTTPS URL:** `https://huggingface.co/litert-community/gemma3-1b-it-int4/resolve/main/gemma3-1b-it-int4.litertlm`

When calling `pkg/modelfetch.Fetch` directly for finer download control, the package exports these options:

| `modelfetch` Option | Effect |
|---|---|
| `WithDir(dir)` / `WithFilename(name)` | Override the local cache directory or output filename. |
| `WithAuthToken(token)` | Explicit bearer token for gated Hugging Face repos (falls back to `$HF_TOKEN` / `$HUGGING_FACE_HUB_TOKEN`). |
| `WithGPU()` / `WithCPU()` / `WithVariant(v)` | Select hardware-specific `.litertlm` filename variants (for example `-gpu.litertlm`). |
| `WithSHA256(hex)` | Verify downloaded artifact digest against an expected SHA-256 checksum. |
| `WithSkipIfExists(on)` | Reuse an existing complete local file without re-downloading. |
| `WithProgress(fn)` | Receive streaming byte progress callbacks. |
| `WithHTTPClient(c)` / `WithTimeout(d)` | Customize HTTP transport or request timeout. |

### Differential Model Sync (`C API 1.1+`)

On runtimes supporting LiteRT-LM C API `1.1.0+`, `PlanModelSync`, `SyncModel`, and `SyncModelCache` compare an existing local `.litertlm` container against a remote `RangeFetcher` (such as `modelfetch.NewHTTPRangeFetcher`) and download only modified sections. Pass `litertlm.WithModelSyncLib(dir)` when the LiteRT-LM shared library has not been loaded yet (empty falls back to `$LITERTLM_LIB`), and `litertlm.WithFullDownloadThreshold(ratio)` to cap the byte ratio above which a full download replaces section patching:

```go
fetcher := modelfetch.NewHTTPRangeFetcher(http.DefaultClient, "litert-community/gemma3-1b-it-int4")
plan, err := litertlm.PlanModelSync(ctx, localPath, fetcher,
	litertlm.WithModelSyncLib(libDir),
	litertlm.WithFullDownloadThreshold(0.80),
)
if err != nil {
	return err
}
fmt.Printf("Up to date: %v | Download: %d B | Reuse: %d B\n",
	plan.UpToDate, plan.BytesToDownload, plan.BytesToReuse)

cachedPath, err := litertlm.SyncModelCache(ctx, cacheDir, "gemma3-1b-it-int4", fetcher)
```

Transport failures and HTTP timeouts map to `StatusUnavailable` and `StatusDeadlineExceeded`, allowing `SyncModelCache` to fall back to a valid cached artifact when the remote fetch fails. Calling `ModelSync` functions against a C API `1.0.0` (`v0.19.1`) library returns `*CError` wrapping `ErrUnimplemented`. See [`examples/model-sync/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/model-sync).

---

## 6. Integration Test Execution

To execute the model matrix battery against local model files:

```bash
# Set paths to staging directory and models directory
export LITERTLM_TEST_LIB="/path/to/litertlm/lib"
export LITERTLM_TEST_MODELS_DIR="/path/to/models"

# Run tests on CPU backend
go test -race -v -run TestModelMatrix ./pkg/litertlm

# Run tests on GPU backend
export LITERTLM_TEST_BACKEND="gpu"
go test -race -v -run TestModelMatrix ./pkg/litertlm
```

For the full multi-tier validation battery (CI micro-models, `v0.19.1` regression, local Windows GPU and Linux/WSL2 CPU matrices, and ephemeral GCP NVIDIA L4 GPU scripts for `gemma-4-26B-A4B-it-gpu`), see the [Testing & Validation Battery](testing.md) guide and [`scripts/test-battery/`](https://github.com/vladimirvivien/litertlm-go/tree/main/scripts/test-battery).
