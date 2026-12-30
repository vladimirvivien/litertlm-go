# Pending Message Batching (`examples/pending-message`)

Demonstrates C API `1.2.0+` prefill-only turn batching via `litertlm.WithHasPendingMessage(true)`, checking `FinishReasonAppended`, and inspecting `Reply.FinishReason()` and `Reply.ExecutorStats()` on the decoding turn.

On runtimes older than C API `1.2.0`, `WithHasPendingMessage` returns `litertlm.ErrUnimplemented` cleanly.

## Run

```bash
go run ./examples/pending-message \
    -get-lib v0.21.0 \
    -get-model litert-community/gemma3-1b-it-int4
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-model` | `""` | Path to a `.litertlm` model file (falls back to `LITERTLM_MODEL`) |
| `-get-model` | `""` | Download a `.litertlm` model from Hugging Face or URL |
| `-lib` | `$LITERTLM_LIB` | Directory holding LiteRT-LM shared libraries |
| `-get-lib` | `""` | Download a LiteRT-LM shared library release (e.g. `v0.21.0`) |
| `-backend` | `"cpu"` | Backend selector (`cpu` or `gpu`) |
| `-context` | Project Orion note | First prefill-only message (`WithHasPendingMessage(true)`) |
| `-question` | launch date question | Second message that runs decoding over the accumulated KV cache |
