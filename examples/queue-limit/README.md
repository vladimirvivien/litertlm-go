# Bounded Concurrency (`examples/queue-limit`)

Demonstrates `litertlm.WithMaxQueueDepth` and `litertlm.ErrBusy` backpressure when multiple goroutines call `Client.Generate` concurrently against a single client.

## Run

Fail fast (`-queue-depth 0`, 1 active call + 0 waiting slots):

```bash
go run ./examples/queue-limit \
    -get-lib v0.21.0 \
    -get-model litert-community/gemma3-1b-it-int4 \
    -queue-depth 0 \
    -workers 3
```

Queue up to 2 waiting callers:

```bash
go run ./examples/queue-limit \
    -get-lib v0.21.0 \
    -get-model litert-community/gemma3-1b-it-int4 \
    -queue-depth 2 \
    -workers 3
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-model` | `""` | Path to a `.litertlm` model file (falls back to `LITERTLM_MODEL`) |
| `-get-model` | `""` | Download a `.litertlm` model from Hugging Face or URL |
| `-lib` | `$LITERTLM_LIB` | Directory holding LiteRT-LM shared libraries |
| `-get-lib` | `""` | Download a LiteRT-LM shared library release (e.g. `v0.21.0`) |
| `-backend` | `"cpu"` | Backend selector (`cpu` or `gpu`) |
| `-queue-depth` | `0` | Waiting slots behind the active call (`0` = fail fast with `ErrBusy`) |
| `-workers` | `3` | Number of concurrent `Generate` goroutines |
| `-prompt` | sample prompt | Prompt sent by each worker |
