# Staging & Building LiteRT-LM C Shared Libraries (Linux & macOS)

`litertlm-go` loads the unified `liblitert-lm` shared library (`liblitert-lm.so` on Linux, `liblitert-lm.dylib` or `libCLiteRTLM_mac.dylib` on macOS) targeting LiteRT-LM **v0.20.1** (C API `1.1.0`) with **v0.19.1** (C API `1.0.0`) as the minimum supported baseline. Official prebuilt shared libraries for **v0.20.1** are distributed in `litert_lm_c_api-1.1.0.zip` (Linux `x86_64`/`arm64`, macOS `arm64`, Windows `x86_64`, and Android) and `CLiteRTLM_mac.xcframework.zip` (universal `arm64`/`x86_64` macOS).

> [!NOTE]
> C API `1.1.0` capabilities (`ModelSync`, `WithToolChoice`, `WithSelectedSignatures`, and `WithDebuggerEnabled`) require a `v0.20.0+` runtime library (`v0.20.1` is staged by default). On macOS, avoid `litert_lm_macos_arm64.tar.gz` — it only contains the CLI tool and auxiliary plugins.

---

## 1. Staging Prebuilt Libraries (Recommended)

### Option A: Automated Provisioning via `litertlm.FetchLib`

`litertlm-go` includes a built-in helper to automatically download and stage the official prebuilts:

```go
package main

import (
    "context"
    "fmt"
    "log"
    "runtime"

    "github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
    // Passing "" automatically selects v0.20.1 for the host platform.
    libDir, err := litertlm.FetchLib(context.Background(), runtime.GOOS, runtime.GOARCH, "")
    if err != nil {
        log.Fatalf("FetchLib failed: %v", err)
    }
    fmt.Printf("LiteRT-LM libraries staged at: %s\n", libDir)
}
```

### Option B: Manual Download

1. Download the prebuilt archive for your platform from [LiteRT-LM v0.20.1](https://github.com/google-ai-edge/LiteRT-LM/releases/tag/v0.20.1):
   * **Linux (`x86_64`/`arm64`) & Apple Silicon macOS (`arm64`):** `litert_lm_c_api-1.1.0.zip`
   * **Intel macOS (`x86_64`) / Universal macOS:** `CLiteRTLM_mac.xcframework.zip`
2. Extract the platform shared library into a local staging directory (e.g., `~/include/litertlm/lib`):
   ```bash
   mkdir -p ~/include/litertlm/lib

   # Linux x86_64 (v0.20.1):
   unzip litert_lm_c_api-1.1.0.zip -d /tmp/litert_lm_c_api
   cp /tmp/litert_lm_c_api/lib/linux_x86_64/liblitert-lm.so ~/include/litertlm/lib/

   # macOS arm64 (v0.20.1 C API zip):
   unzip litert_lm_c_api-1.1.0.zip -d /tmp/litert_lm_c_api
   cp /tmp/litert_lm_c_api/lib/macos_arm64/liblitert-lm.dylib ~/include/litertlm/lib/

   # macOS arm64 / x86_64 universal (v0.20.1 XCFramework):
   unzip CLiteRTLM_mac.xcframework.zip -d /tmp/CLiteRTLM_mac
   cp /tmp/CLiteRTLM_mac/CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib ~/include/litertlm/lib/liblitert-lm.dylib
   ```
3. Set the environment variable:
   ```bash
   export LITERTLM_LIB=~/include/litertlm/lib
   ```

---

## 2. Testing Your Staged Libraries

Download a `.litertlm` model file (such as `gemma3-1b-it-int4.litertlm`) from Hugging Face's [LiteRT Community](https://huggingface.co/litert-community), then run an example:

```bash
# CPU inference
LITERTLM_LIB=~/include/litertlm/lib go run ./examples/hello \
    -model ~/models/gemma3-1b-it-int4.litertlm \
    -backend cpu

# GPU inference (Linux / macOS)
LITERTLM_LIB=~/include/litertlm/lib go run ./examples/chat \
    -model ~/models/gemma3-1b-it-int4.litertlm \
    -backend gpu
```

---

## 3. Building from Source with Bazel (Advanced / Custom Builds)

If you are modifying the C++ engine or building custom operator extensions, you can compile from source using Bazel.

### Prerequisites

| Platform | Dependencies |
|---|---|
| Linux | `clang` (v16+), `git-lfs`, `bazelisk` |
| macOS | Xcode Command Line Tools (`xcode-select --install`), `brew install git-lfs bazelisk` |

### Step 1: Clone Repository and Pull LFS Assets

```bash
git clone https://github.com/google-ai-edge/LiteRT-LM.git
cd LiteRT-LM
git checkout v0.20.1 # or v0.19.1 for C API 1.0.0 baseline
git lfs install --local
git lfs pull
```

### Step 2: Build the Unified Shared Library

Upstream provides the unified C-API target `//c:litert-lm`:

```bash
bazelisk build //c:litert-lm
```

> [!NOTE]
> If building from exact tag `v0.20.0` or `v0.20.1` on Linux with Control Flow Integrity (CFI) enabled or expecting `DT_SONAME` on `liblitert-lm.so` / `ModelSync` range-fetcher callbacks, include the post-`v0.20` upstream `c/model_sync.cc` (`AdaptFetcher` no-CFI) and `DT_SONAME` fixes from `main`.

### Step 3: Stage Built Binaries

Copy the compiled library to your staging directory:

```bash
export LITERTLM_LIB=~/include/litertlm/lib
mkdir -p $LITERTLM_LIB

# Linux
cp bazel-bin/c/liblitert-lm.so $LITERTLM_LIB/

# macOS
cp bazel-bin/c/liblitert-lm.dylib $LITERTLM_LIB/
```

---

## 4. Troubleshooting

| Symptom | Cause | Solution |
|---|---|---|
| Link error *"not an object or archive"* on a `prebuilt/*` library | LFS pointer file, not binary | Run `git lfs install --local && git lfs pull` |
| `liblitert-lm.so: cannot open shared object file` | Library directory not staged or `LITERTLM_LIB` unset | Ensure `$LITERTLM_LIB` contains `liblitert-lm.so` (or pass `WithLib`) |
| `NewEngine` returns an initialization error | Model path invalid, unsupported backend, or insufficient memory | Check model file integrity, backend constraint, and available RAM/VRAM |
| Empty `default.profraw` files appear on exit | Upstream binaries built with LLVM profiling | Set `export LLVM_PROFILE_FILE=/dev/null` in environment |
