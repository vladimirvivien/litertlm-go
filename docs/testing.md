# Testing & Validation Battery

This guide documents the full `litertlm-go` verification battery so any release or runtime upgrade can be replicated across local workstations, CI runners, and cloud GPU VMs.

Runnable helper scripts live under [`scripts/test-battery/`](https://github.com/vladimirvivien/litertlm-go/tree/main/scripts/test-battery).

---

## Tiered Battery Overview

| Tier | Scope | Models | Backend | Automation |
| :--- | :--- | :--- | :--- | :--- |
| **Tier 0** | Go hygiene, unit tests, `-race -short`, ARM64 cross-compiles | None | N/A | `.github/workflows/ci.yml` (`build`, `cross-compile`) |
| **Tier 1** | Multi-OS live E2E (`ubuntu-latest`, `macos-latest`, `windows-latest`) | `MNN-Pocket-0.3B_int8_ekv2048.litertlm` (305 MB) + `embeddinggemma-2-text-270m.litertlm` (157 MB) | CPU (`v0.21.0`) | `.github/workflows/ci.yml` (`integration`) via `internal/cifetch` |
| **Tier 2** | C API `1.0.0` backward-compatibility regression | Any local LLM + optional embedding model | CPU (`v0.19.1`) | `run-local.star --var legacy_lib_dir=...` |
| **Tier 3** | Local multi-model matrix & `v0.9.x` feature suite | 6–11 models (275 MB – 6.24 GB) + multimodal embedding (370 MB) | Windows GPU (WebGPU + DXC) & Linux/WSL2 CPU | `run-local.star` |
| **Tier 4** | Ephemeral cloud GPU largest-model matrix & benchmarks | `gemma-4-E4B-it-gpu` (3.2 GB), `gemma-4-12B-it-gpu` (6.1 GB), `gemma-4-26B-A4B-it-gpu` (15.9 GB) | Linux NVIDIA L4 GPU (Vulkan, 24 GB VRAM) | `run-gcp-gpu.star`, `gcp-gpu-setup.star`, `gcp-gpu-run.star` |

---

## Environment Variables

| Variable | Purpose |
| :--- | :--- |
| `LITERTLM_TEST_LIB` | Directory containing the staged LiteRT-LM shared library (`liblitert-lm.so`, `liblitert-lm.dylib`, or `litert-lm.dll` + DXC DLLs on Windows GPU). |
| `LITERTLM_TEST_MODEL` | Path to a single LLM `.litertlm` file for feature integration tests. |
| `LITERTLM_TEST_EMBED_MODEL` | Path to an embedding `.litertlm` file for `TestLive_Phase3a_EmbeddingClientEndToEnd` and embedding option tests. |
| `LITERTLM_TEST_VIDEO_MODEL` | Optional path to a video-capable `.litertlm` file for `TestLive_V092_VideoFrames`. |
| `LITERTLM_TEST_MODELS_DIR` | Directory scanned recursively for `.litertlm` files by `TestModelMatrix`. |
| `LITERTLM_TEST_BACKEND` | Backend selector (`cpu` or `gpu`; defaults to `cpu` in tests). |
| `LITERTLM_TEST_REQUIRE_LIVE` | Set to `1` or `true` to fail instead of skip when required live test variables (`LITERTLM_TEST_LIB`, `LITERTLM_TEST_MODEL`, `LITERTLM_TEST_EMBED_MODEL`) are unset. Does not fail `TestModelMatrix` or `TestLive_V092_VideoFrames`. |
| `LLVM_PROFILE_FILE` | Suppresses empty `default.profraw` files emitted by upstream prebuilt binaries. Set to `/dev/null` on Linux/macOS or `NUL` on Windows. |
| `VK_DRIVER_FILES` | On headless Linux NVIDIA GPU VMs, set to `/usr/share/vulkan/icd.d/nvidia_icd.json` so Vulkan selects the hardware ICD. |
| `HF_TOKEN` | Required only when downloading gated Hugging Face repositories (such as `gemma-3-270m-it` or `Gemma3-1B-IT`). All Tier 1 and Tier 4 models are public and ungated. |

---

## Tier 0 — Go Hygiene, Unit Tests & ARM64 Cross-Compile

Run the same checks enforced by `.github/workflows/ci.yml`:

=== "Linux / macOS"

    ```bash
    export LLVM_PROFILE_FILE=/dev/null
    go mod tidy
    go fix ./...
    go fmt ./...
    test -z "$(gofmt -s -l .)"
    go vet ./...
    staticcheck ./...
    golangci-lint run ./...
    go test -race -short ./...
    go build ./...
    for os in windows linux darwin; do
      CGO_ENABLED=0 GOOS="$os" GOARCH=arm64 go build ./pkg/...
    done
    ```

=== "Starkite (`kite`)"

    ```bash
    kite run ./scripts/test-battery/run-local.star \
      --sandbox-enabled=false --env-inherit --timeout 600 \
      --var hygiene=true --var short=true --var cross_compile=true
    ```

---

## Tier 1 — Replicating Multi-OS CI Live E2E Locally

CI provisions LiteRT-LM `v0.21.0` and two public ungated micro-models using `internal/cifetch`, which dogfoods `libfetch.Fetch` and `litertlm.FetchModel`:

- `litert-community/MNN-Pocket-0.3B:MNN-Pocket-0.3B_int8_ekv2048.litertlm` (305 MB)
- `litert-community/embeddinggemma-2-text-270m-litert-lm` (157 MB)

Replicate the CI job locally:

=== "Linux / macOS"

    ```bash
    export LLVM_PROFILE_FILE=/dev/null
    go run ./internal/cifetch -lib-cache /tmp/litertlm-ci/lib -model-cache /tmp/litertlm-ci/models
    export LITERTLM_TEST_LIB=/tmp/litertlm-ci/lib
    export LITERTLM_TEST_MODEL=/tmp/litertlm-ci/models/MNN-Pocket-0.3B_int8_ekv2048.litertlm
    export LITERTLM_TEST_EMBED_MODEL=/tmp/litertlm-ci/models/embeddinggemma-2-text-270m.litertlm
    export LITERTLM_TEST_BACKEND=cpu
    export LITERTLM_TEST_REQUIRE_LIVE=1
    go test -p 1 -race -v -timeout 15m ./pkg/litertlm
    ```

=== "Windows PowerShell"

    ```powershell
    $Env:LLVM_PROFILE_FILE = "NUL"
    go run ./internal/cifetch -lib-cache "$Env:TEMP\litertlm-ci\lib" -model-cache "$Env:TEMP\litertlm-ci\models"
    $Env:LITERTLM_TEST_LIB = "$Env:TEMP\litertlm-ci\lib"
    $Env:LITERTLM_TEST_MODEL = "$Env:TEMP\litertlm-ci\models\MNN-Pocket-0.3B_int8_ekv2048.litertlm"
    $Env:LITERTLM_TEST_EMBED_MODEL = "$Env:TEMP\litertlm-ci\models\embeddinggemma-2-text-270m.litertlm"
    $Env:LITERTLM_TEST_BACKEND = "cpu"
    $Env:LITERTLM_TEST_REQUIRE_LIVE = "1"
    go test -p 1 -race -v -timeout 15m ./pkg/litertlm
    ```

`-p 1` serializes package runs to avoid concurrent FFI staging contention. To verify the strict live guard works, unset `LITERTLM_TEST_LIB` and `LITERTLM_TEST_MODEL` with `LITERTLM_TEST_REQUIRE_LIVE=1` and confirm `go test -run TestConversation_RenderMessage_NonEmpty ./pkg/litertlm` exits non-zero.

---

## Tier 2 — C API `1.0.0` (`v0.19.1`) Backward-Compatibility Regression

Verify that C API `1.2.0` and `1.1.0` constructors and setters return `*CError` wrapping `ErrUnimplemented` without panicking on a `v0.19.1` runtime:

```powershell
# PowerShell (or pass --var legacy_lib_dir=... to run-local.star)
$Env:LLVM_PROFILE_FILE = "NUL"
$Env:LITERTLM_TEST_LIB = "$Env:LOCALAPPDATA\litertlm-go\lib\v0.19.1\windows_x86_64"
$Env:LITERTLM_TEST_MODEL = "$Env:USERPROFILE\models\gemma3-1b-it-int4.litertlm"
$Env:LITERTLM_TEST_EMBED_MODEL = "$Env:LOCALAPPDATA\litertlm-go\models\embeddinggemma-2-text-vision-440m.litertlm"
$Env:LITERTLM_TEST_BACKEND = "cpu"
$Env:LITERTLM_TEST_REQUIRE_LIVE = "1"
go test -race -v -timeout 5m -run "TestLive_V093_|TestLive_V092_|TestLive_V021_" ./pkg/litertlm
```

---

## Tier 3 — Local Multi-Model Battery

### Model Catalog

Store local `.litertlm` files in a dedicated directory (for example `~/models` on Linux/WSL2 native ext4 or `$Env:USERPROFILE\models` on Windows).

| Model File | Approx. Size | Hugging Face Source | Gated |
| :--- | ---: | :--- | :---: |
| `mobile_actions_q8_ekv1024.litertlm` | 276 MB | `litert-community/functiongemma-270m-ft-mobile-actions` | Yes (`auto`) |
| `gemma3-270m-it-q8.litertlm` | 290 MB | `litert-community/gemma-3-270m-it` | Yes (`auto`) |
| `gemma3-1b-it-int4.litertlm` | 557 MB | `litert-community/Gemma3-1B-IT` | Yes (`auto`) |
| `Qwen3-0.6B.litertlm` | 586 MB | `litert-community/Qwen3-0.6B` | No |
| `gemma-4-E2B-it.litertlm` | 2.47 GB | `litert-community/gemma-4-E2B-it-litert-lm` | No |
| `gemma-3n-E2B-it-int4.litertlm` | 3.49 GB | `litert-community/gemma-3n-E2B-it-int4` | Yes (`auto`) |
| `gemma-4-E4B-it.litertlm` | 3.49 GB | `litert-community/gemma-4-E4B-it-litert-lm` | No |
| `Phi-4-mini-instruct_multi-prefill-seq_q8_ekv4096.litertlm` | 3.73 GB | `litert-community/Phi-4-mini-instruct` | No |
| `gemma-3n-E4B-it-int4.litertlm` | 4.69 GB | `litert-community/gemma-3n-E4B-it-int4` | Yes (`auto`) |
| `qwen3_4b_channelwise_int8_float32kv.litertlm` | 5.41 GB | Community Qwen 3 4B INT8 artifact | — |
| `gemma-4-12B-it.litertlm` | 6.24 GB | `litert-community/gemma-4-12B-it-litert-lm` | No |
| `embeddinggemma-2-text-vision-440m.litertlm` | 370 MB | `litert-community/embeddinggemma-2-text-vision-440m-litert-lm` | No |

When downloading large files from Hugging Face with `curl`, pass `--http1.1 --retry 5 --retry-all-errors -fSL -C -` to avoid HTTP/2 stream resets on multi-GB transfers.

### Windows `amd64` GPU (WebGPU + DXC)

Stage `v0.21.0` (`litert-lm.dll`, `dxcompiler.dll`, `dxil.dll`) using `litertlm.FetchLib` or per [`LITERTLM-BUILD-WINDOWS.md`](https://github.com/vladimirvivien/litertlm-go/blob/main/LITERTLM-BUILD-WINDOWS.md), then run:

```powershell
kite run ./scripts/test-battery/run-local.star `
    --sandbox-enabled=false --env-inherit --timeout 2400 `
    --var lib_dir="$Env:LOCALAPPDATA\litertlm-go\lib\v0.21.0\windows_x86_64" `
    --var models_dir="$Env:USERPROFILE\models" `
    --var feature_model="$Env:USERPROFILE\models\gemma-4-E4B-it.litertlm" `
    --var embed_model="$Env:LOCALAPPDATA\litertlm-go\models\embeddinggemma-2-text-vision-440m.litertlm" `
    --var legacy_lib_dir="$Env:LOCALAPPDATA\litertlm-go\lib\v0.19.1\windows_x86_64" `
    --var backend=gpu
```

### Linux / WSL2 `amd64` CPU

On WSL2, keep `.litertlm` files and the temporary repository copy on the native ext4 filesystem (`$HOME/models`, `/tmp`) rather than `/mnt/c` to avoid 9P I/O bottlenecks.

```bash
kite run ./scripts/test-battery/run-local.star \
  --sandbox-enabled=false --env-inherit --timeout 1800 \
  --var lib_dir="$HOME/.cache/litertlm-go/lib/v0.21.0/linux_x86_64" \
  --var models_dir="$HOME/models" \
  --var feature_model="$HOME/models/gemma-4-E2B-it.litertlm" \
  --var backend=cpu
```

### Expected Skips & Backend Notes

- **`mobile_actions_q8_ekv1024` / `gemma3-270m-it-q8` on Windows WebGPU:** `TokenizeRoundTrip` passes; `ChatSend` and `StreamingCoherence` skip when GPU kernels emit pad-only output over the full token budget (`isStrippedPadGeneration` in `model_matrix_test.go`).
- **`gemma-4-E2B-it.litertlm` (CPU bundle) on Windows GPU:** Skips cleanly when the runtime rejects CPU-only bundle layouts on GPU (`backend "gpu" unsupported`).
- **`has_pending_message` subtest:** Skips cleanly on models whose prompt template does not support single-turn rendering (returns `ErrInvalidArgument`).
- **`TestLive_V092_VideoFrames`:** Skips unless `LITERTLM_TEST_VIDEO_MODEL` is set.

---

## Tier 4 — Remote GCP Linux NVIDIA L4 GPU Battery (Largest Models)

### Hardware Sizing

Use a `g2-standard-8` VM (1× NVIDIA L4, 24 GB VRAM, 8 vCPUs, **32 GB host RAM**) with a **120 GB** boot disk (`ubuntu-accelerator-2404-amd64-with-nvidia-580`). Avoid `g2-standard-4` (16 GB host RAM) when testing `gemma-4-26B-A4B-it-gpu.litertlm` (15.88 GB), which needs additional host RAM during deserialization.

Spot provisioning (`--provisioning-model=SPOT --instance-termination-action=DELETE`) avoids common on-demand stockouts; `run-gcp-gpu.star` tries Spot across multiple zones first and falls back to standard on-demand unless `--var spot_only=true` is set (or `--var standard_only=true` to request on-demand directly).

### Automated Run (Starkite + `gcloud`)

```bash
kite run ./scripts/test-battery/run-gcp-gpu.star \
  --sandbox-enabled=false --env-inherit --timeout 4800 \
  --var project=my-gcp-project
```

Optional variables:

- `--var spot_only=true`: fail rather than falling back to on-demand instances.
- `--var standard_only=true`: skip Spot and provision on-demand capacity directly.
- `--var run_decision_probe=true`: also run `TestLive_V093_DecisionEngine` on E4B and 12B GPU (expected to return `ErrUnimplemented` on `v0.21.0` Linux `GpuArtisan`; see baseline notes below).
- `--var dry_run=true`: print resolved provisioning, upload, setup, run, and delete commands without creating GCP resources.

On every exit path, `run-gcp-gpu.star` retries VM deletion up to 3 times, checks for and deletes any orphaned boot disk, prints `gcloud compute instances list` and `gcloud compute disks list` to confirm removal, and removes the temporary archive. On Windows, it invokes `lib/gcloud.py` directly via Cloud SDK's Python interpreter to avoid `cmd.exe` quoting issues.

### Manual Replication Steps

1. **Create VM** (example zone `us-east1-c`):
   ```bash
   gcloud --quiet compute instances create litertlm-test-gpu \
     --project=my-gcp-project --zone=us-east1-c \
     --machine-type=g2-standard-8 \
     --provisioning-model=SPOT --instance-termination-action=DELETE \
     --maintenance-policy=TERMINATE \
     --image-family=ubuntu-accelerator-2404-amd64-with-nvidia-580 \
     --image-project=ubuntu-os-accelerator-images \
     --boot-disk-size=120GB \
     --boot-disk-auto-delete
   ```
2. **Upload repository archive and Starkite scripts** (on Windows, use bare relative remote filenames with `gcloud compute scp` for `pscp.exe` compatibility):
   ```bash
   tar -czf litertlm-repo.tar.gz --exclude=.jj --exclude=.git .
   gcloud compute scp --zone=us-east1-c --project=my-gcp-project \
     litertlm-repo.tar.gz scripts/test-battery/gcp-gpu-setup.star scripts/test-battery/gcp-gpu-run.star \
     litertlm-test-gpu:
   ```
3. **Install Starkite and bootstrap Go 1.26.2, `libnvidia-gl-580-server`, LunarG Vulkan 1.4, and `nvidia-drm modeset=1`** (script stages under `$HOME/l4-test` — never `/tmp` — and reboots):
   ```bash
   gcloud compute ssh litertlm-test-gpu --zone=us-east1-c --project=my-gcp-project \
     --command="mkdir -p \$HOME/.local/bin && curl -fSL -o \$HOME/.local/bin/kite https://github.com/project-starkite/starkite/releases/latest/download/kite-linux-amd64 && chmod +x \$HOME/.local/bin/kite && \$HOME/.local/bin/kite run ./gcp-gpu-setup.star --sandbox-enabled=false --env-inherit --timeout 900"
   ```
   Wait ~45s for reboot, then confirm `nvidia-smi` responds. Key setup details:
   - Install `libnvidia-gl-580-server` (not the non-server desktop package).
   - Use LunarG signing key `https://packages.lunarg.com/lunarg-signing-key-pub.asc` (root path, not `/vulkan/`).
   - Export `VK_DRIVER_FILES=/usr/share/vulkan/icd.d/nvidia_icd.json` before invoking `vulkaninfo --summary` or GPU inference.
4. **Download `v0.21.0` + large Gemma 4 GPU models and run tests/benchmarks:**
   ```bash
   gcloud compute ssh litertlm-test-gpu --zone=us-east1-c --project=my-gcp-project \
     --command="\$HOME/.local/bin/kite run ./gcp-gpu-run.star --sandbox-enabled=false --env-inherit --timeout 3600"
   ```
   Models tested (all public and ungated, verified with byte-size checks):
   - `gemma-4-E4B-it-gpu.litertlm` (`litert-community/gemma-4-E4B-it-litert-lm`, `> 3.0 GB`)
   - `gemma-4-12B-it-gpu.litertlm` (`litert-community/gemma-4-12B-it-litert-lm`, `> 6.0 GB`)
   - `gemma-4-26B-A4B-it-gpu.litertlm` (`litert-community/gemma-4-26B-A4B-it-litert-lm`, `> 15.5 GB`)
5. **Delete VM and verify zero remaining resources:**
   ```bash
   gcloud --quiet compute instances delete litertlm-test-gpu --zone=us-east1-c --project=my-gcp-project
   gcloud --quiet compute instances list --project=my-gcp-project
   gcloud --quiet compute disks list --project=my-gcp-project
   ```
   Both list commands must report `Listed 0 items.`.

---

## Reference Baselines (`v0.9.4` / LiteRT-LM `v0.21.0`)

### Windows `amd64` GPU (`TestModelMatrix`: `357.05s`, `v0.9.x` suite on `gemma-4-E4B-it`: `254.68s`)

| Model | Size | Result | Duration |
| :--- | ---: | :--- | ---: |
| `mobile_actions_q8_ekv1024` | 275.6 MB | PASS (`TokenizeRoundTrip`; chat/stream skipped — GPU pad-only) | `11.60s` |
| `gemma3-270m-it-q8` | 289.9 MB | PASS (`TokenizeRoundTrip`; chat/stream skipped — GPU pad-only) | `14.39s` |
| `gemma3-1b-it-int4` | 557.3 MB | PASS (3/3) | `8.94s` |
| `Qwen3-0.6B` | 585.8 MB | PASS (3/3) | `9.58s` |
| `gemma-4-E2B-it` | 2,468.3 MB | SKIP (CPU bundle unsupported on Windows GPU) | `0.47s` |
| `gemma-3n-E2B-it-int4` | 3,486.5 MB | PASS (3/3) | `15.47s` |
| `gemma-4-E4B-it` | 3,490.0 MB | PASS (3/3) | `16.12s` |
| `Phi-4-mini-instruct_multi-prefill-seq_q8_ekv4096` | 3,729.0 MB | PASS (3/3) | `23.52s` |
| `gemma-3n-E4B-it-int4` | 4,691.6 MB | PASS (3/3) | `21.14s` |
| `qwen3_4b_channelwise_int8_float32kv` | 5,409.6 MB | PASS (3/3) | `117.32s` |
| `gemma-4-12B-it` | 6,244.3 MB | PASS (3/3) | `118.47s` |

### Linux / WSL2 `amd64` CPU (`TestModelMatrix`: `57.28s`, `v0.9.x` suite on `gemma-4-E2B-it`: `17.75s`)

| Model | Size | Result | Duration |
| :--- | ---: | :--- | ---: |
| `mobile_actions_q8_ekv1024` | 276 MB | PASS (3/3) | `1.02s` |
| `gemma3-1b-it-int4` | 558 MB | PASS (3/3) | `1.85s` |
| `Qwen3-0.6B` | 586 MB | PASS (3/3) | `18.13s` |
| `gemma-4-E2B-it` | 2.5 GB | PASS (3/3) | `2.33s` |
| `gemma-3n-E2B-it-int4` | 3.5 GB | PASS (3/3) | `5.71s` |
| `Phi-4-mini-instruct_multi-prefill-seq_q8_ekv4096` | 3.7 GB | PASS (3/3) | `28.24s` |

### NVIDIA L4 GPU (24 GB VRAM, Vulkan, `TestModelMatrix`: `30.77s`)

Steady-state turn-2 numbers from `examples/benchmarks -backend gpu`:

| Model | Size | Matrix Time | Init Time | TTFT | Prefill | Decode | `V092` GPU Artisan (`KVCacheInt8`) |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: | :--- |
| `gemma-4-E4B-it-gpu` | 3.20 GB | `4.98s` | `2.25s` | `60.9 ms` | `338.5 tok/s` | `51.2 tok/s` | — |
| `gemma-4-12B-it-gpu` | 6.11 GB | `7.15s` | `2.25s` | `150.9 ms` | `139.7 tok/s` | `45.5 tok/s` | PASS (`4.94s`) |
| `gemma-4-26B-A4B-it-gpu` | 15.88 GB | `18.63s` | `16.03s` | `135.4 ms` | `155.7 tok/s` | `50.5 tok/s` | PASS (`18.07s`) |

**Upstream `GpuArtisan` limitation (`v0.21.0`):** On Linux Vulkan `GpuArtisan` (`gemma-4-E4B-it-gpu` and `gemma-4-12B-it-gpu`), `Client.Decide` returns `*CError` wrapping `ErrUnimplemented` (`Decode for logits output not implemented for backend: GpuArtisan`). CPU and Windows WebGPU GPU execute `DecisionEngine` normally.
