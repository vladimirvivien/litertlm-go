#!/usr/bin/env bash
# Downloads LiteRT-LM linux_x86_64 prebuilts and large Gemma 4 GPU models,
# then runs the GPU test matrix, GPU Artisan option tests, optional DecisionEngine
# probe, and benchmarks on an NVIDIA L4 VM.
#
# Environment variables:
#   LITERTLM_VERSION    Release version to stage (default: v0.21.0)
#   C_API_VERSION       C API archive version suffix (default: 1.2.0)
#   RUN_DECISION_PROBE  Set to 1 to run TestLive_V093_DecisionEngine (default: 0;
#                       Linux GpuArtisan returns ErrUnimplemented in v0.21.0)

set -euo pipefail

export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"
export LLVM_PROFILE_FILE=/dev/null
export VK_DRIVER_FILES=/usr/share/vulkan/icd.d/nvidia_icd.json

LITERTLM_VERSION="${LITERTLM_VERSION:-v0.21.0}"
C_API_VERSION="${C_API_VERSION:-1.2.0}"
RUN_DECISION_PROBE="${RUN_DECISION_PROBE:-0}"

WORK_DIR="$HOME/l4-test"
LIB_DIR="$WORK_DIR/lib"
MODEL_DIR="$WORK_DIR/models"
mkdir -p "$LIB_DIR" "$MODEL_DIR"

echo "=== GPU & Vulkan verification ==="
nvidia-smi
vulkaninfo --summary || { echo "VULKAN_SUMMARY_FAILED" >&2; exit 2; }
free -h
df -h "$HOME"

echo "=== Staging LiteRT-LM ${LITERTLM_VERSION} linux_x86_64 ==="
if [ ! -s "$LIB_DIR/liblitert-lm.so" ]; then
  curl --http1.1 --retry 5 --retry-all-errors -fSL -o "$WORK_DIR/c_api.zip" \
    "https://github.com/google-ai-edge/LiteRT-LM/releases/download/${LITERTLM_VERSION}/litert_lm_c_api-${C_API_VERSION}.zip"
  unzip -o -j "$WORK_DIR/c_api.zip" "lib/linux_x86_64/liblitert-lm.so" -d "$LIB_DIR"
  rm -f "$WORK_DIR/c_api.zip"
fi
ls -lh "$LIB_DIR/liblitert-lm.so"

dl_model() {
  local name="$1" url="$2" min_bytes="$3"
  local dest="$MODEL_DIR/$name"
  echo "=== Downloading $name ==="
  curl --http1.1 --retry 5 --retry-all-errors -fSL -C - -o "$dest" "$url"
  local sz
  sz=$(stat -c%s "$dest")
  echo "$name size=$sz bytes"
  if [ "$sz" -lt "$min_bytes" ]; then
    echo "ERROR: $name smaller than expected ($sz < $min_bytes)" >&2
    exit 3
  fi
}

dl_model "gemma-4-E4B-it-gpu.litertlm" \
  "https://huggingface.co/litert-community/gemma-4-E4B-it-litert-lm/resolve/main/gemma-4-E4B-it-gpu.litertlm" \
  3000000000
dl_model "gemma-4-12B-it-gpu.litertlm" \
  "https://huggingface.co/litert-community/gemma-4-12B-it-litert-lm/resolve/main/gemma-4-12B-it-gpu.litertlm" \
  6000000000
dl_model "gemma-4-26B-A4B-it-gpu.litertlm" \
  "https://huggingface.co/litert-community/gemma-4-26B-A4B-it-litert-lm/resolve/main/gemma-4-26B-A4B-it-gpu.litertlm" \
  15500000000

cd "$WORK_DIR/repo"
set +e

echo "=== 1. TestModelMatrix (GPU: E4B, 12B, 26B-A4B) ==="
LITERTLM_TEST_LIB="$LIB_DIR" LITERTLM_TEST_MODELS_DIR="$MODEL_DIR" LITERTLM_TEST_BACKEND=gpu \
  go test -race -v -timeout 20m -run TestModelMatrix ./pkg/litertlm
RC_MAT=$?
echo "RC_MAT=$RC_MAT"

echo "=== 2a. TestLive_V092_GPUArtisanAndEmbeddingOptions (12B GPU) ==="
LITERTLM_TEST_LIB="$LIB_DIR" LITERTLM_TEST_MODEL="$MODEL_DIR/gemma-4-12B-it-gpu.litertlm" LITERTLM_TEST_BACKEND=gpu \
  go test -race -v -timeout 10m -run TestLive_V092_GPUArtisanAndEmbeddingOptions ./pkg/litertlm
RC_V092_12B=$?
echo "RC_V092_12B=$RC_V092_12B"

echo "=== 2b. TestLive_V092_GPUArtisanAndEmbeddingOptions (26B-A4B GPU) ==="
LITERTLM_TEST_LIB="$LIB_DIR" LITERTLM_TEST_MODEL="$MODEL_DIR/gemma-4-26B-A4B-it-gpu.litertlm" LITERTLM_TEST_BACKEND=gpu \
  go test -race -v -timeout 15m -run TestLive_V092_GPUArtisanAndEmbeddingOptions ./pkg/litertlm
RC_V092_26B=$?
echo "RC_V092_26B=$RC_V092_26B"

RC_V093_E4B="skip"
RC_V093_12B="skip"
if [ "$RUN_DECISION_PROBE" = "1" ]; then
  echo "=== 3a. TestLive_V093_DecisionEngine probe (E4B GPU) ==="
  LITERTLM_TEST_LIB="$LIB_DIR" LITERTLM_TEST_MODEL="$MODEL_DIR/gemma-4-E4B-it-gpu.litertlm" LITERTLM_TEST_BACKEND=gpu \
    go test -race -v -timeout 10m -run TestLive_V093_DecisionEngine ./pkg/litertlm
  RC_V093_E4B=$?
  echo "RC_V093_E4B=$RC_V093_E4B"

  echo "=== 3b. TestLive_V093_DecisionEngine probe (12B GPU) ==="
  LITERTLM_TEST_LIB="$LIB_DIR" LITERTLM_TEST_MODEL="$MODEL_DIR/gemma-4-12B-it-gpu.litertlm" LITERTLM_TEST_BACKEND=gpu \
    go test -race -v -timeout 10m -run TestLive_V093_DecisionEngine ./pkg/litertlm
  RC_V093_12B=$?
  echo "RC_V093_12B=$RC_V093_12B"
fi

echo "=== 4. examples/benchmarks -backend gpu (E4B, 12B, 26B-A4B) ==="
RC_BENCH_ALL=0
for m in gemma-4-E4B-it-gpu.litertlm gemma-4-12B-it-gpu.litertlm gemma-4-26B-A4B-it-gpu.litertlm; do
  echo "--- benchmark: $m ---"
  go run ./examples/benchmarks -lib "$LIB_DIR" -model "$MODEL_DIR/$m" -backend gpu
  rc=$?
  echo "RC_BENCH_$m=$rc"
  if [ "$rc" -ne 0 ]; then
    RC_BENCH_ALL=1
  fi
done

echo "L4_SUMMARY mat=$RC_MAT v092_12b=$RC_V092_12B v092_26b=$RC_V092_26B v093_e4b=$RC_V093_E4B v093_12b=$RC_V093_12B bench=$RC_BENCH_ALL"
if [ "$RC_MAT" -ne 0 ] || [ "$RC_V092_12B" -ne 0 ] || [ "$RC_V092_26B" -ne 0 ] || [ "$RC_BENCH_ALL" -ne 0 ]; then
  exit 1
fi
