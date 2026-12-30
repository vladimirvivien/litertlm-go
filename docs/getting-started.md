# Getting Started with litertlm-go

!!! tip "Prefer a guided walkthrough?"

    Follow [Your First Local LLM App in 5 Minutes](tutorial-first-app.md) for a step-by-step tutorial with capability inspection and benchmarks, or jump straight to the [Examples Gallery](examples.md) to browse all 53 runnable CLI programs.

`litertlm-go` supports two setup workflows:
1. **Fully Programmatic Setup (Recommended):** Automatically downloads and caches both the native C libraries and the model artifact in Go without manual setup steps.
2. **Manual Provisioning:** Manually download the `.litertlm` model file and native shared libraries, specifying their paths via environment variables or options.

---

## 1. Prerequisites

1. **Go 1.26 or newer**.
2. **Install the package:**
   ```bash
   go get github.com/vladimirvivien/litertlm-go@latest
   ```

---

## 2. Method 1: Fully Programmatic Setup (Recommended)

In this workflow, Go automatically fetches the platform prebuilt libraries (`litertlm.FetchLib`) and downloads the `.litertlm` model from Hugging Face (`litertlm.FetchModel`):

### Go Program (`main.go`)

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
	ctx := context.Background()

	// 1. Automatically fetch and cache native LiteRT-LM shared libraries
	// ("" selects v0.21.0 for the host platform)
	libDir, err := litertlm.FetchLib(ctx, runtime.GOOS, runtime.GOARCH, "")
	if err != nil {
		log.Fatalf("FetchLib failed: %v", err)
	}

	// 2. Automatically download and cache the model from Hugging Face
	modelPath, err := litertlm.FetchModel(ctx, "litert-community/gemma3-1b-it-int4")
	if err != nil {
		log.Fatalf("FetchModel failed: %v", err)
	}

	// 3. Initialize the client using the staged library and model
	client, err := litertlm.New(ctx,
		litertlm.WithLib(libDir),
		litertlm.WithModel(modelPath),
	)
	if err != nil {
		log.Fatalf("Client initialization failed: %v", err)
	}
	defer client.Close()

	// 4. Generate text
	text, err := client.Generate(ctx, "Write a haiku about the sea.")
	if err != nil {
		log.Fatalf("Generation failed: %v", err)
	}
	fmt.Println(text)
}
```

### Running the Program

```bash
go run main.go
```

For lower-level library staging control (custom cache directory, custom HTTP client, progress logging, or CPU-only Windows staging that skips DXC), call `pkg/libfetch.Fetch` directly:

| `libfetch` Option | Effect |
|---|---|
| `WithVersion(ver)` | Target LiteRT-LM release tag (defaults to `libfetch.DefaultVersion`, currently `v0.21.0`). |
| `WithDir(dir)` | Override the local library staging directory. |
| `WithPlatform(p)` | Override the normalized platform identifier (`linux_x86_64`, `linux_arm64`, `macos_arm64`, `macos_x86_64`, `windows_x86_64`, `windows_arm64`). |
| `WithBackend(b)` | Pass `"cpu"` on Windows to skip staging DirectX Shader Compiler (`dxcompiler.dll`, `dxil.dll`). |
| `WithHTTPClient(c)` | Supply a custom `*http.Client` for downloads. |
| `WithLogf(fn)` | Receive download and extraction progress log lines. |

---

## 3. Method 2: Manual Model & Library Provisioning

If you already have a model file and native shared libraries on disk:

### Step 1: Obtain the Model File

Download a `.litertlm` model from Hugging Face's [LiteRT Community](https://huggingface.co/litert-community) (e.g., `gemma3-1b-it-int4.litertlm` or `gemma-4-E2B-it.litertlm`).

### Step 2: Obtain the Shared Libraries

Download the C-API release archive from [LiteRT-LM v0.21.0](https://github.com/google-ai-edge/LiteRT-LM/releases/tag/v0.21.0) (`litert_lm_c_api-1.2.0.zip` for Linux, Apple Silicon macOS, and Windows `x86_64`/`arm64`; or `CLiteRTLM_mac.xcframework.zip` for Intel/universal macOS):

=== "Linux (x86_64)"

    ```bash
    mkdir -p ~/include/litertlm/lib
    curl -LO https://github.com/google-ai-edge/LiteRT-LM/releases/download/v0.21.0/litert_lm_c_api-1.2.0.zip
    unzip litert_lm_c_api-1.2.0.zip -d /tmp/litert_lm_c_api
    cp /tmp/litert_lm_c_api/lib/linux_x86_64/liblitert-lm.so ~/include/litertlm/lib/
    ```

=== "macOS (Apple Silicon & Intel)"

    ```bash
    mkdir -p ~/include/litertlm/lib
    curl -LO https://github.com/google-ai-edge/LiteRT-LM/releases/download/v0.21.0/CLiteRTLM_mac.xcframework.zip
    unzip CLiteRTLM_mac.xcframework.zip -d /tmp/CLiteRTLM_mac
    cp /tmp/CLiteRTLM_mac/CLiteRTLM_mac.xcframework/macos-arm64_x86_64/libCLiteRTLM_mac.dylib ~/include/litertlm/lib/liblitert-lm.dylib
    ```

=== "Windows (PowerShell)"

    ```powershell
    $Env:LITERTLM_LIB = "$Env:USERPROFILE\include\litertlm\lib"
    New-Item -ItemType Directory -Path $Env:LITERTLM_LIB -Force | Out-Null
    Invoke-WebRequest -Uri https://github.com/google-ai-edge/LiteRT-LM/releases/download/v0.21.0/litert_lm_c_api-1.2.0.zip -OutFile litert_lm_c_api.zip
    Expand-Archive -Path litert_lm_c_api.zip -DestinationPath .\litert_lm_c_api -Force
    Copy-Item .\litert_lm_c_api\lib\windows_x86_64\bin\litert-lm.dll $Env:LITERTLM_LIB\
    ```

### Step 3: Go Program (`main.go`)

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/vladimirvivien/litertlm-go/pkg/litertlm"
)

func main() {
	ctx := context.Background()

	client, err := litertlm.New(ctx,
		litertlm.WithLib(os.Getenv("LITERTLM_LIB")),
		litertlm.WithModel(os.Getenv("LITERTLM_MODEL")),
	)
	if err != nil {
		fmt.Printf("Initialization failed: %v\n", err)
		os.Exit(1)
	}
	defer client.Close()

	text, err := client.Generate(ctx, "Write a haiku about the sea.")
	if err != nil {
		fmt.Printf("Generation failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(text)
}
```

### Step 4: Run with Environment Variables

=== "Linux / macOS"

    ```bash
    LITERTLM_LIB=~/include/litertlm/lib \
    LITERTLM_MODEL=~/models/gemma3-1b-it-int4.litertlm \
        go run main.go
    ```

=== "Windows (PowerShell)"

    ```powershell
    $Env:LITERTLM_LIB = "$Env:USERPROFILE\include\litertlm\lib"
    $Env:LITERTLM_MODEL = "$Env:USERPROFILE\models\gemma3-1b-it-int4.litertlm"
    go run main.go
    ```

---

## 4. Expected Output

Both methods produce text completions directly from the model:

```text
Blue whispers rise and fall,
Waves crash and secrets hold low,
Ocean breathes its peace now.
```

---

## 5. Inspecting Model Capabilities & Runtime Version

Before initializing a full inference engine, inspect a `.litertlm` artifact with `litertlm.InspectModel` to discover supported input modalities, thinking support, function calling, speculative decoding support, and default sampler settings without allocating KV caches or weights. You can also query the loaded runtime version with `litertlm.APIVersion()`:

```go
if err := litertlm.Load(os.Getenv("LITERTLM_LIB"), "cpu", ""); err != nil {
	log.Fatal(err)
}
maj, min, pat, err := litertlm.APIVersion()
if err != nil {
	log.Fatal(err)
}
caps, err := litertlm.InspectModel(os.Getenv("LITERTLM_MODEL"))
if err != nil {
	log.Fatal(err)
}
fmt.Printf("C API %d.%d.%d | vision=%v audio=%v thinking=%v tools=%v spec=%v\n",
	maj, min, pat,
	caps.SupportsVision(), caps.SupportsAudio(),
	caps.SupportsThinking, caps.SupportsFunctionCalling, caps.SupportsSpeculativeDecoding,
)
```

See [`examples/capabilities/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/capabilities) for a runnable inspector program.

---

## Next Steps

* **Hands-on walkthroughs** → [Tutorials Overview](tutorials.md)
* **All 53 runnable examples** → [Examples Gallery](examples.md)
* **Client options & configuration** → [Client Guide](client.md)
* **Multi-turn chat & conversations** → [Chat Guide](chat.md)
* **Automated tool and function calling** → [Tools Guide](tools.md)
* **Multimodal embeddings & search** → [Embeddings Guide](embeddings.md)
* **Experimental probabilistic decisions** → [Decisions Guide](decisions.md)
* **Structured JSON decoding** → [Structured Output Guide](structured-output.md)
* **Model scaling and memory sizing** → [Supported Models](models.md)
* **Low-level C-API control** → [Low-Level API](low-level.md)
* **Testing & validation battery** → [Testing Battery](testing.md)
* **Common runtime issues** → [Troubleshooting](troubleshooting.md)
