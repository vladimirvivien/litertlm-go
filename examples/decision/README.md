# decision

Evaluates `noul` (boolean), `choice` (classification), and `score` (ordered rubric rating) questions over a shared text input using the experimental LiteRT-LM Decision Engine (`c/decision_engine.h`, C API `1.2.0+`).

## Run

Standalone `DecisionClient` (default):

```bash
go run ./examples/decision -get-lib v0.21.0 -get-model litert-community/gemma3-1b-it-int4
```

Shared engine via `Client.Decide`:

```bash
go run ./examples/decision -get-lib v0.21.0 -get-model litert-community/gemma3-1b-it-int4 -shared
```

Custom input, backend, and softmax temperature:

```bash
go run ./examples/decision \
  -lib /abs/path/to/lib \
  -model /abs/path/to/model.litertlm \
  -backend gpu \
  -temp 0.8 \
  -text "I was charged twice on invoice #1042 and need a refund."
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-model` | `""` | Path to a local `.litertlm` LLM model (falls back to `LITERTLM_MODEL`) |
| `-get-model` | `""` | Download a `.litertlm` model from Hugging Face or URL |
| `-lib` | `$LITERTLM_LIB` | Directory containing LiteRT-LM shared libraries |
| `-get-lib` | `""` | Download a LiteRT-LM shared library release (e.g. `v0.21.0`) |
| `-backend` | `"cpu"` | Backend selector (`cpu`, `gpu`, or `npu`) |
| `-shared` | `false` | Reuse a `Client` engine via `Client.Decide` instead of `NewDecisionClient` |
| `-temp` | `0` | Softmax temperature (`> 0`); `0` uses the engine default |
| `-text` | sample alert | Input text evaluated across all questions in a single request |
| `-extra-text` | `""` | Optional second text segment; uses `DecideMulti` when set |
