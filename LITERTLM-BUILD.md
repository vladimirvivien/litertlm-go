# Staging & Building LiteRT-LM C Shared Libraries (Linux & macOS)

`litertlm-go` loads the unified `liblitert-lm` shared library (`liblitert-lm.so` on Linux, `liblitert-lm.dylib` or `libCLiteRTLM_mac.dylib` on macOS) targeting LiteRT-LM **v0.20.0** (C API `1.1.0`) on macOS and **v0.19.1** (C API `1.0.0`) as the minimum cross-platform prebuilt baseline. Official prebuilt shared libraries are distributed in `CLiteRTLM_mac.xcframework.zip` (`v0.20.0`, universal `arm64`/`x86_64` macOS C API `1.1.0`) and `litert_lm_c_api-1.0.0.zip` (`v0.19.1`, Linux and macOS C API `1.0.0`).

> [!NOTE]
> C API `1.1.0` capabilities (`ModelSync`, `WithToolChoice`, `WithSelectedSignatures`, and `WithDebuggerEnabled`) require a `v0.20.0+` runtime library. On macOS, `CLiteRTLM_mac.xcframework.zip` provides C API `1.1.0` directly (note `litert_lm_macos_arm64.tar.gz` only contains the CLI tool and auxiliary plugins). On Linux, build `//c:litert-lm` from source at tag `v0.20.0` (or `main`) until cross-platform prebuilt archives include `1.1.0`.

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
    // Passing "" automatically selects the latest prebuilt for the platform
    // (v0.20.0 on macOS, v0.19.1 on Linux).
    libDir, err := litertlm.FetchLib(context.Background(), runtime.GOOS, runtime.GOARCH, "")
    if err != nil {
        log.Fatalf("FetchLib failed: %v", err)
    }
    fmt.Printf("LiteRT-LM libraries staged at: %s\n", libDir)
}
```

### Option B: Manual Download

1. Download the prebuilt archive for your platform:
   * **macOS (`v0.20.0`, C API `1.1.0` universal `arm64`/`x86_64`):** `CLiteRTLM_mac.xcframework.zip` from [LiteRT-LM v0.20.0](https://github.com/google-ai-edge/LiteRT-LM/releases/tag/v0.20.0).
   * **Linux (`v0.19.1`, C API `1.0.0`):** `litert_lm_c_api-1.0.0.zip` from [LiteRT-LM v0.19.1](https://github.com/google-ai-edge/LiteRT-LM/releases/tag/v0.19.1).
2. Extract the platform shared library into a local staging directory (e.g., `~/include/litertlm/lib`):
   ```bash
   mkdir -p ~/include/litertlm/lib

   # Linux x86_64 (v0.19.1):
   unzip litert_lm_c_api-1.0.0.zip -d /tmp/litert_lm_c_api
   cp /tmp/litert_lm_c_api/lib/linux_x86_64/liblitert-lm.so ~/include/litertlm/lib/

   # macOS arm64 / x86_64 (v0.20.0):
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
git checkout v0.20.0 # or v0.19.1 for C API 1.0.0 baseline
git lfs install --local
git lfs pull
```

### Step 2: Build the Unified Shared Library

Upstream provides the unified C-API target `//c:litert-lm`:

```bash
bazelisk build //c:litert-lm
```

> [!NOTE]
> If building from exact tag `v0.20.0` on Linux with Control Flow Integrity (CFI) enabled or expecting `DT_SONAME` on `liblitert-lm.so` / `ModelSync` range-fetcher callbacks, include the post-`v0.20.0` upstream `c/model_sync.cc` (`AdaptFetcher` no-CFI) and `DT_SONAME` fixes from `main`.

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
