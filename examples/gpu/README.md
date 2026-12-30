# Example: GPU-Accelerated Inference

Configures a `Client` for the GPU backend, opens a `Chat` (applying the
model's chat template), and streams tokens from a single prompt.

For benchmark collection (init time, time-to-first-token, per-turn
prefill / decode throughput), see
[`examples/benchmarks/`](../benchmarks).

## What this example shows

- Configuring `litertlm.New` with `litertlm.WithBackend("gpu")` and `litertlm.WithMaxTokens`.
- Opening a templated conversation with `client.NewChat`.
- Streaming tokens with `Chat.SendStream`.

## Prerequisites

1. LiteRT-LM shared library staged in `LITERTLM_LIB` (or fetched with `-get-lib v0.21.0`):

   - Linux: `liblitert-lm.so`
   - macOS: `liblitert-lm.dylib`
   - Windows: `litert-lm.dll` plus DirectX Shader Compiler (`dxcompiler.dll`, `dxil.dll`)

2. A `.litertlm` chat-tuned model (e.g. Gemma 4).

## Run

```bash
go run ./examples/gpu \
    -get-lib v0.21.0 \
    -model /abs/path/to/gemma-4-E2B-it.litertlm
```

Or point `-lib` / `LITERTLM_LIB` at an existing directory:

```bash
LITERTLM_LIB=/abs/path/to/lib \
    go run ./examples/gpu \
    -model /abs/path/to/gemma-4-E2B-it.litertlm
```

| Flag         | Default                                                      |
| ------------ | ------------------------------------------------------------ |
| `-model`     | `$LITERTLM_MODEL` (required unless `-get-model` is set)      |
| `-get-model` | `""` (Hugging Face repo/shorthand or URL)                    |
| `-get-lib`   | `""` (e.g. `v0.21.0`)                                        |
| `-lib`       | `$LITERTLM_LIB`                                              |
| `-prompt`         | `"Summarise Go's approach to concurrency in one paragraph."` |
| `-max`            | `1024`                                                       |
| `-kv-cache`       | `""` (`default` or `int8`; experimental Artisan GPU, C API `1.2.0+`) |
| `-head-chunk-mib` | unset (`< 0` disables, `0` autosizes, `> 0` target MiB; C API `1.2.0+`) |
| `-gpu-ir`         | unset (`true` / `false` for `WithGPUUseIRModel`; C API `1.1.0+`) |

## Expected output

```
Go's approach to concurrency centers on goroutines and channels:
lightweight threads scheduled by the runtime that communicate over
typed pipes …
```
