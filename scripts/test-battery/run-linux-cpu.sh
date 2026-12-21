#!/usr/bin/env bash
# Runs the litertlm-go short test suite, multi-model matrix, and v0.9.x live
# feature suite on Linux or WSL2 (CPU by default).
#
# Environment variables:
#   LITERTLM_TEST_LIB         Staging directory with liblitert-lm.so
#   LITERTLM_TEST_MODELS_DIR  Optional directory of .litertlm files for TestModelMatrix
#   LITERTLM_TEST_MODEL       Optional path to a single .litertlm model for v0.9.x live tests
#   LITERTLM_TEST_EMBED_MODEL Optional path to an embedding .litertlm model
#   LITERTLM_TEST_BACKEND     Backend selector (default: cpu)
#   RUN_SHORT                 Set to 0 to skip `go test -race -short ./...` (default: 1)

set -uo pipefail

if [ -d "/usr/local/go/bin" ]; then
  export PATH="/usr/local/go/bin:$HOME/go/bin:$PATH"
fi
export LLVM_PROFILE_FILE=/dev/null

BACKEND="${LITERTLM_TEST_BACKEND:-cpu}"
RUN_SHORT="${RUN_SHORT:-1}"
RC_SHORT=0
RC_MAT=0
RC_SUITE=0

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$REPO_ROOT" || exit 1

if [ "$RUN_SHORT" = "1" ]; then
  echo "=== go test -race -short ./... ==="
  go test -race -short -timeout 60s ./...
  RC_SHORT=$?
fi

if [ -n "${LITERTLM_TEST_MODELS_DIR:-}" ]; then
  if [ -z "${LITERTLM_TEST_LIB:-}" ]; then
    echo "ERROR: LITERTLM_TEST_LIB is required when LITERTLM_TEST_MODELS_DIR is set" >&2
    exit 2
  fi
  echo "=== TestModelMatrix ($BACKEND): $LITERTLM_TEST_MODELS_DIR ==="
  LITERTLM_TEST_LIB="$LITERTLM_TEST_LIB" \
  LITERTLM_TEST_MODELS_DIR="$LITERTLM_TEST_MODELS_DIR" \
  LITERTLM_TEST_BACKEND="$BACKEND" \
  go test -race -v -timeout 15m -run TestModelMatrix ./pkg/litertlm
  RC_MAT=$?
fi

if [ -n "${LITERTLM_TEST_MODEL:-}" ]; then
  if [ -z "${LITERTLM_TEST_LIB:-}" ]; then
    echo "ERROR: LITERTLM_TEST_LIB is required when LITERTLM_TEST_MODEL is set" >&2
    exit 2
  fi
  RUN_PATTERN="TestLive_V093_|TestLive_V092_|TestLive_V091_|TestLive_V021_"
  if [ -n "${LITERTLM_TEST_EMBED_MODEL:-}" ]; then
    RUN_PATTERN="${RUN_PATTERN}|TestLive_Phase3a_EmbeddingClientEndToEnd"
  fi
  echo "=== Live v0.9.x suite ($BACKEND): $LITERTLM_TEST_MODEL ==="
  LITERTLM_TEST_LIB="$LITERTLM_TEST_LIB" \
  LITERTLM_TEST_MODEL="$LITERTLM_TEST_MODEL" \
  LITERTLM_TEST_EMBED_MODEL="${LITERTLM_TEST_EMBED_MODEL:-}" \
  LITERTLM_TEST_BACKEND="$BACKEND" \
  LITERTLM_TEST_REQUIRE_LIVE=1 \
  go test -race -v -timeout 10m -run "$RUN_PATTERN" ./pkg/litertlm
  RC_SUITE=$?
fi

echo "LINUX_SUMMARY short=$RC_SHORT matrix=$RC_MAT suite=$RC_SUITE"
if [ "$RC_SHORT" -ne 0 ] || [ "$RC_MAT" -ne 0 ] || [ "$RC_SUITE" -ne 0 ]; then
  exit 1
fi
