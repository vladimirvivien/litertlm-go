# Example: Candidate-Completion Scoring

Prefills a prompt, scores a candidate completion against it, and
reads the log-probability and tokenized length from the returned
`Responses` handle.

## What this example shows

- `Session.RunPrefill(inputs)` — establish the prompt context.
- `Session.ScoreTexts(targets, storeTokenLengths)` — score one or more
  candidates against the prefilled context.
- `Responses.Score(i)` — log-probability score for candidate `i`.
- `Responses.TokenLength(i)` — tokenized length when
  `storeTokenLengths=true` was passed; otherwise `(0, false)`.

## Prerequisites

1. LiteRT-LM shared library files staged in `LITERTLM_LIB`.
2. A `.litertlm` model (e.g. Gemma 4).

## Run

```bash
LITERTLM_LIB=/abs/path/to/dist/lib \
    go run ./examples/score \
    -model /abs/path/to/gemma-4-E4B-it.litertlm
```

Override the prompt, a single candidate, or multiple single-token candidates (C API `1.1.0+`):

```bash
go run ./examples/score -model … \
    -prompt "The capital of Spain is" \
    -target " Madrid."

# C API 1.1.0+ (LiteRT-LM v0.20.0+): score multiple single-token candidates in one step
go run ./examples/score -model … \
    -prompt "Pick a digit: " \
    -targets "1,2"
```

| Flag       | Default                             | Notes                                                                    |
| ---------- | ----------------------------------- | ------------------------------------------------------------------------ |
| `-model`   | (required)                          | Path to a `.litertlm` model.                                             |
| `-prompt`  | `"The capital of France is"`        | Prefilled context.                                                       |
| `-target`  | `" Paris."`                         | Single candidate completion (supported on all C API 1.0+ runtimes).      |
| `-targets` | `""`                                | Comma-separated single-token candidates (overrides `-target`; C API 1.1+). |
| `-max`     | `2048`                              |                                                                          |
| `-backend` | `"cpu"`                             |                                                                          |
| `-lib`     | `$LITERTLM_LIB`                     |                                                                          |

## Expected output

```
prompt:     "The capital of France is"
candidates: [" Paris."]
[0] text=" Paris." score=-6.558003 (ok=true) tokenLen=2 (ok=true)
```

The score is a log-probability: lower absolute magnitude indicates
higher model probability for that completion. Compare single completions
with `-target`, or pass comma-separated single-token candidates via `-targets`
on C API `1.1.0+` runtimes.
