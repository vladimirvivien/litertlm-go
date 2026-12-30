# Tool Observer & Standalone Tools (`examples/tool-observer`)

Demonstrates:

- Standalone `litertlm.NewTool` constructors (not globally registered on `Client`).
- Serialized lifecycle callbacks via `litertlm.WithToolObserver` (`ToolEventCall` and `ToolEventResult`).
- Parallel handler dispatch with `litertlm.WithMaxConcurrentTools`.
- Optional manual interception using `litertlm.WithReturnToolRequests(true)`.

## Run

Auto-dispatch with observer logs and parallel handlers:

```bash
go run ./examples/tool-observer \
    -get-lib v0.21.0 \
    -get-model litert-community/gemma3-1b-it-int4 \
    -concurrency 2
```

Intercept tool requests manually without running handlers:

```bash
go run ./examples/tool-observer \
    -get-lib v0.21.0 \
    -get-model litert-community/gemma3-1b-it-int4 \
    -manual
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-model` | `""` | Path to a `.litertlm` model file (falls back to `LITERTLM_MODEL`) |
| `-get-model` | `""` | Download a `.litertlm` model from Hugging Face or URL |
| `-lib` | `$LITERTLM_LIB` | Directory holding LiteRT-LM shared libraries |
| `-get-lib` | `""` | Download a LiteRT-LM shared library release (e.g. `v0.21.0`) |
| `-backend` | `"cpu"` | Backend selector (`cpu` or `gpu`) |
| `-concurrency` | `2` | Max concurrent tool handlers via `WithMaxConcurrentTools` |
| `-manual` | `false` | Return tool calls via `WithReturnToolRequests(true)` instead of dispatching |
| `-prompt` | Boston weather & time | Prompt passed to `Chat.Send` |
