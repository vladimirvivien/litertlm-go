# Decisions (Experimental)

The Decision Engine answers typed probabilistic questions about shared text input by scoring next-token option probabilities without autoregressive text decoding. All questions in one request share the input prefill where supported by the model.

> **Experimental API:** These wrappers bind `c/decision_engine.h`, introduced in **LiteRT-LM C API `1.2.0` (`v0.21.0`)**. Upstream marks the C API as experimental and may change signatures or drop the `experimental_` prefix in later runtime releases. Calls against older runtimes (`< 1.2.0`) return `*CError` wrapping `ErrUnimplemented`.

## Limits and Behavior

- **Text inputs only.** Image and audio inputs are rejected by the runtime. Multiple strings passed to `DecideMulti` are joined with newlines.
- **Stateless calls.** Every `Decide` / `DecideMulti` call starts from an empty context; no KV-cache state is retained across calls.
- **Option and level counts.** Choice and score questions accept **2 to 26** options or levels (labeled A–Z internally).
- **Question IDs.** 1 to 1000 questions per request with unique IDs of 1 to 64 characters matching `[A-Za-z0-9_-]` and non-empty instructions. Option IDs must be non-empty, at most 128 bytes, with no control characters or leading/trailing whitespace.
- **Temperature.** Optional softmax temperature via `WithDecisionTemperature(temp)` must be finite and `> 0`.
- **Backend support (`v0.21.0`).** CPU and Windows WebGPU GPU execute `DecisionEngine` normally. On Linux Vulkan `GpuArtisan` (`gemma-4-*-gpu.litertlm`), the upstream runtime returns `*CError` wrapping `ErrUnimplemented` (`Decode for logits output not implemented for backend: GpuArtisan`).

## Question Types

| Type | Constructor | Answer Fields |
|---|---|---|
| **Noul** (boolean) | `NewNoulQuestion(id, instructions, opts...)` | `Noul` (probability in `[0, 1]`), `NoulValue` (`Noul >= 0.5`), `Confidence` (`max(Noul, 1-Noul)`) |
| **Choice** (classification) | `NewChoiceQuestion(id, instructions, options...)` | `Choice` (most likely option ID), `OptionIDs`, `Probabilities` (sum to `1.0`), `Confidence` |
| **Score** (ordered rubric) | `NewScoreQuestion(id, instructions, levels...)` | `Score` (expected level in `[0, K-1]`), `MostLikelyLevel` (0-based index), `Probabilities` (sum to `1.0`), `Confidence` |

Optional descriptions refine prompt wording:

- Noul: `WithTrueDescription("...")`, `WithFalseDescription("...")`
- Choice: `DecisionChoiceOption{ID: "billing", Description: "Invoices and refunds"}`
- Score: levels are passed in order from lowest (`0`) to highest (`K-1`).

Unknown future `DecisionAnswerType` values are tolerated: `Answers()` populates `ID`, `Type`, and `Confidence` without failing.

## Standalone `DecisionClient`

Use `NewDecisionClient` when a process only evaluates decision requests:

```go
dc, err := litertlm.NewDecisionClient(ctx,
    litertlm.WithLib(libDir),
    litertlm.WithModel(modelPath),
    litertlm.WithBackend("cpu"),
)
if err != nil {
    return err
}
defer dc.Close()

questions := []litertlm.DecisionQuestionSpec{
    litertlm.NewNoulQuestion("is_urgent", "Does this report an outage?"),
    litertlm.NewChoiceQuestion("team", "Route this ticket.",
        litertlm.DecisionChoiceOption{ID: "billing", Description: "Charges and refunds"},
        litertlm.DecisionChoiceOption{ID: "infra", Description: "Outages and servers"},
    ),
    litertlm.NewScoreQuestion("severity", "Rate severity.",
        "Informational", "Minor", "Degraded", "Critical",
    ),
}

answers, err := dc.Decide(ctx, "Database cluster unreachable; checkout returns 503.", questions)
```

`DecisionClient` mirrors `EmbeddingClient` lifecycle methods: `Close`, `Engine`, `Settings`, `Capabilities` (cached defensive clone), `Decide`, and `DecideMulti`.

## Shared Engine (`Client.Decide`)

Call `client.Decide` or `client.DecideMulti` on an existing `Client` to share model weights, tokenizer, and executor memory with generative calls:

```go
answers, err := client.Decide(ctx, input, questions, litertlm.WithDecisionTemperature(0.8))
```

On the first decision call, `Client` lazily allocates a child `DecisionEngine` via `Engine.NewDecisionEngine()`. `Client.Close()` always destroys the child `DecisionEngine` before deleting the parent `Engine`.

## Concurrency and Single-Threaded Mode

- Both `Client` and `DecisionClient` honor `WithMaxQueueDepth(n)`: excess callers fail immediately with `ErrBusy`.
- On a single `DecisionEngine`, calls are serialized internally.
- When `WithSingleThreadedExecution(true)` is set on a shared `Client`, calls on the child `DecisionEngine` must not overlap with calls on the parent `Engine` or any `Session` / `Conversation` created from it. Enable `WithMaxQueueDepth` to serialize all inference calls across the `Client`.

## Low-Level Handles

For direct handle reuse across requests, use the C API `1.2.0` wrappers directly:

- Engine: `NewDecisionEngine(settings)`, `engine.NewDecisionEngine()`, `DecisionEngine.Decide(inputs, req)`, `DecisionEngine.Delete()`
- Request construction: `NewNoulQuestionHandle`, `NewChoiceQuestionHandle`, `NewScoreQuestionHandle`, `NewDecisionOptionHandle`, `NewDecisionRequestHandle` (plus `SetTrueDescription`, `SetFalseDescription`, `SetDescription`, `AddOption`, `AddLevel`, `SetTemperature`, `AddQuestion`, `Delete`)
- Response reading: `NumAnswers`, `AnswerIDAt`, `AnswerTypeAt`, `ConfidenceAt`, `NoulAt`, `NoulValueAt`, `ChoiceAt`, `ScoreAt`, `MostLikelyLevelAt`, `NumProbabilitiesAt`, `ProbabilitiesAt`, `OptionIDsAt`, `Answers`, `Delete`

All strings and slices returned by `DecisionResponse` accessors are copied into Go memory and remain valid after `Delete()`.

See [`examples/decision/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/decision) for a runnable program covering both standalone and shared modes.
