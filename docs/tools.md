# Tools

Tools let the model trigger function calls — fetching weather, doing
arithmetic, looking up records — and incorporate the results back into
its reply. `litertlm-go` offers two flavors:

| Flavor        | Constructor                | Dispatch                                              |
|---------------|----------------------------|-------------------------------------------------------|
| `RawTool`     | `NewRawTool`               | Manual — `Reply.ToolCalls()` + `Chat.SendToolResult`  |
| `ManagedTool` | `NewTool` / `RegisterTool` | Framework dispatches the typed handler                |

Both implement `ToolDefinition` and may be mixed in the same
`WithTool(...)` call.

```go
type ToolDefinition interface {
    Name() string
    Description() string
    Parameters() map[string]any
}
```

## `NewTool` and `RegisterTool` — typed tools with auto-dispatch

`NewTool` builds a standalone `*ManagedTool[I, O]` without binding its name globally on a `Client`, allowing handlers to close over per-request state cleanly. `RegisterTool` builds the same `*ManagedTool[I, O]` and additionally records its name on the `Client` so duplicates fail early:

```go
type WeatherInput struct {
    Location string `description:"city and state, e.g. 'Boston, MA'"`
}
type WeatherOutput struct {
    Forecast string `json:"forecast"`
}

// Standalone per-chat tool (no Client registration):
weather, err := litertlm.NewTool("get_weather",
    "Get a weather forecast for a US city",
    func(ctx context.Context, in WeatherInput) (WeatherOutput, error) {
        return WeatherOutput{Forecast: forecastFor(in.Location)}, nil
    })

// Or register globally on a Client:
weather, err = litertlm.RegisterTool(client, "get_weather",
    "Get a weather forecast for a US city",
    func(ctx context.Context, in WeatherInput) (WeatherOutput, error) {
        return WeatherOutput{Forecast: forecastFor(in.Location)}, nil
    })
```

### Schema reflection rules

When you register a Go function as a tool, the library automatically translates the input struct into a JSON Schema. The rules are simple:

* **Exported Fields**: Only exported fields are included in the schema.
* **Names & Descriptions**: Field names default to the Go field name (lowercased) or are customized using the `json` tag. You can add descriptions using the `description` tag.
* **Required vs. Optional**: Non-pointer fields are required; pointer fields are optional.
* **Supported Types**: Supports strings, booleans, integers, floats, slices, arrays, nested structs, and pointers.

The input type `I` must be a struct or a pointer-to-struct. Other types will return an error during registration.

### Generated schema shape

The resulting parameters map matches the OpenAI / Anthropic
function-calling convention:

```json
{
    "type": "object",
    "properties": {
        "location": {"type": "string", "description": "city and state, e.g. 'Boston, MA'"}
    },
    "required": ["location"]
}
```

## `NewRawTool` — hand-built declarations

For declarations that don't fit the reflection rules (dynamic
parameters, hand-crafted schemas, tools whose handlers live outside
the chat lifecycle), construct the parameters map yourself:

```go
search := litertlm.NewRawTool("search_web",
    "Search the public web",
    map[string]any{
        "type": "object",
        "properties": map[string]any{
            "query": map[string]any{"type": "string"},
        },
        "required": []string{"query"},
    })
```

`RawTool` carries a name, description, and parameters but no handler.
The model can call it; the caller handles the call manually with
`Reply.ToolCalls()` and `Chat.SendToolResult`.

## Attaching tools to a chat

`WithTool` is variadic and accepts any `ToolDefinition`:

```go
chat, _ := client.NewChat(ctx,
    litertlm.WithSystemPrompt("..."),
    litertlm.WithTool(weather, search, calcAdd),
)
defer chat.Close()
```

Multiple `WithTool(...)` calls accumulate. Duplicate names error at
`NewChat` time.

## Auto-dispatch loop

When the chat has at least one `ManagedTool` registered, `Chat.Send`
runs a dispatch loop:

```mermaid
flowchart TD
    S["Send(user message)"] --> T["transport.SendMessage -> reply"]
    T --> Q1{"Reply has tool calls?"}
    Q1 -->|No| R["Return reply"]
    Q1 -->|Yes| Q2{"Every call dispatchable?"}
    Q2 -->|No| M["Return reply for manual handling"]
    Q2 -->|Yes| H["Invoke each ManagedTool handler"]
    H --> B["Bundle tool results and loop"]
    B --> T
```

A call is **dispatchable** when its name maps to a `ManagedTool` in
the chat's registry. `RawTool` entries and unknown names are
non-dispatchable; if any call in a reply is non-dispatchable, the
loop returns the reply for the caller to handle the whole turn
manually.

`Chat.SendToolResult` enters the same loop — the model's response to
a tool result might trigger more calls, which the framework dispatches
the same way.

### Per-call dispatch knobs

Three `RuntimeOption` values control dispatch on a per-`Send*` basis
(see [Chat → Per-call options](chat.md#per-call-options) for the full
list):

- `WithMaxConcurrentTools(n)` — when a reply contains multiple tool
  calls, dispatch handlers concurrently capped at `n` in-flight.
  `n <= 1` (the default) is sequential. Result ordering in the
  follow-up tool-role message matches the model's call order
  regardless of completion order. Handlers must be safe to invoke
  from multiple goroutines when `n > 1`.
- `WithReturnToolRequests(true)` — bypass dispatch entirely for the
  current `Send` / `SendMulti` / `SendToolResult`. The first reply
  carrying tool calls is returned via `Reply.ToolCalls()` for manual
  handling. Streaming methods ignore the flag.
- `WithMaxToolHops(n)` — see below; applies at `NewChat` time, not
  per call.

### `WithMaxToolHops(n)` — cap iterations

Each iteration is one model→tool→model round-trip. The default cap is
**5**; override per chat:

```go
chat, _ := client.NewChat(ctx,
    litertlm.WithTool(weather),
    litertlm.WithMaxToolHops(3),
)
```

Exceeding the cap returns an error matching
`errors.Is(err, ErrToolHopsExceeded)`. Use `errors.As` to a
`*ToolHopsError` for the partial last reply:

```go
reply, err := chat.Send(ctx, prompt)
if err != nil {
    var hops *litertlm.ToolHopsError
    if errors.As(err, &hops) {
        log.Printf("model still calling tools after %d hops", hops.Hops)
        log.Printf("last reply: %s", hops.LastReply.Raw())
    }
    return err
}
```

`n <= 0` is ignored (default applies). The cap exists to bound a
runaway model, not to disable dispatch — chats with no `ManagedTool`
registered never enter the loop.

## Observing Tool Dispatch (`WithToolObserver`)

Attach `WithToolObserver(fn func(ToolEvent))` to `client.NewChat` to receive lifecycle events (`ToolEventCall` before invocation, `ToolEventResult` after invocation) across both `Send` / `SendMulti` and `SendStream` / `SendMultiStream`:

```go
chat, err := client.NewChat(ctx,
    litertlm.WithTool(weather),
    litertlm.WithToolObserver(func(ev litertlm.ToolEvent) {
        if ev.Kind == litertlm.ToolEventResult {
            log.Printf("hop=%d tool=%s dur=%v err=%v informed=%v",
                ev.Hop, ev.Call.Function.Name, ev.Duration, ev.Err, ev.Informed)
        }
    }),
)
```

Callbacks are serialized across parallel tool workers (`WithMaxConcurrentTools > 1`) and shared across `Chat.Clone()`. When a handler fails under `ToolPolicyInformOnError`, `ToolEventResult` sets `Err` to the handler error and `Informed: true`.

## `ToolPolicy` — error handling per tool

Each `ManagedTool` carries a `ToolPolicy` set with `WithToolPolicy`
at registration time. The policy controls what happens when the
handler returns an error during dispatch:

| Policy                          | Behavior                                                                    |
|---------------------------------|-----------------------------------------------------------------------------|
| `ToolPolicyReturnOnError` (default) | Propagate the error from `Chat.Send`; loop ends. The model is not informed. |
| `ToolPolicyInformOnError`       | Marshal `{"error": "<err.Error()>"}` as the tool's response and continue. The model can retry, apologize, or pick a different tool. |

```go
// Default: a validation error stops the loop and surfaces to the caller.
validate, _ := litertlm.RegisterTool(client, "validate_input", "...",
    func(ctx context.Context, in ValidateInput) (Validated, error) {
        return doValidate(in)
    })

// Inform-on-error: transient failures the model can react to.
weather, _ := litertlm.RegisterTool(client, "get_weather", "...",
    func(ctx context.Context, in WeatherInput) (WeatherOutput, error) {
        return forecastFor(in.Location)
    },
    litertlm.WithToolPolicy(litertlm.ToolPolicyInformOnError))
```

Pick `ToolPolicyReturnOnError` for invariants the framework should
defend (a corrupted state is a programmer bug; bubble it up). Pick
`ToolPolicyInformOnError` for transient failures the model can
reasonably handle conversationally (rate limits, retryable network
errors, ambiguous queries the model might rephrase).

## Streaming

`SendStream` and `SendMultiStream` run the same dispatch loop as
`Send` / `SendMulti`. Text chunks from each turn are yielded
immediately; intermediate `Final` markers from inner turns are
suppressed. The iterator emits one trailing synthetic `Final` chunk
after the loop terminates. Replies whose tool calls include any
non-dispatchable entry (a `RawTool` or an unknown name) end the
stream with an error.

Streaming methods ignore `WithReturnToolRequests` — manual handling
of tool calls requires a `*Reply`, so use `Send` for that flow.

## Controlling Tool Selection (`WithToolChoice`)

Per-turn tool choice constrains whether the model calls any tool, avoids calling tools, or calls a specific named function. Pass `WithConstrainedDecoding(true)` at `NewChat` time and pass `WithToolChoice(...)` on `Chat.Send` or `Chat.SendStream`:

| Constructor | Policy |
|---|---|
| `ToolChoiceAuto()` | Model decides whether to invoke a tool or respond with text. |
| `ToolChoiceNone()` | Prevents tool calls on the turn. |
| `ToolChoiceRequired()` | Forces at least one tool call from the registered tools. |
| `ToolChoiceFunction(name)` | Forces invocation of the named function. |
| `ToolChoiceAllowedTools(mode, names...)` | Restricts callable tools to `names` under `"auto"` or `"required"` mode. |
| `ToolChoiceRawJSON(rawJSON)` | Supplies an OpenAI `tool_choice` JSON payload verbatim. |

```go
reply, err := chat.Send(ctx, "Check the weather in Boston.",
    litertlm.WithToolChoice(litertlm.ToolChoiceFunction("get_weather")),
)
if errors.Is(err, litertlm.ErrUnimplemented) {
    // Loaded LiteRT-LM library does not expose C API 1.1+ tool_choice.
}
```

`WithToolChoice` requires LiteRT-LM C API `1.1+`; against C API `1.0.0`, the call fails cleanly with a `*CError` wrapping `ErrUnimplemented`. Starting in LiteRT-LM `v0.21.0` (`C API 1.2.0`), LLGuidance is the default tool-calling constraint backend in official prebuilts. On older `v0.20.x` prebuilt binaries, only `ToolChoiceAuto()` is enabled and non-`"auto"` policies return `ErrFailedPrecondition` unless compiled from source with `--define=LITERT_LM_FST_CONSTRAINTS_DISABLED=1`. See [`examples/tool-choice/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/tool-choice).

## See also

- [Tutorial: Tool-Calling Agents & KV-Cache Branching](tutorial-tools-branching.md) — end-to-end walkthrough of `RegisterTool`, `ToolPolicy`, `ToolChoice`, and `Chat.Clone`.
- [Examples Gallery](examples.md) — all 53 runnable repository examples.
- [`examples/autotool/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/autotool)
  — auto-dispatch with a typed handler.
- [`examples/tool-observer/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/tool-observer)
  — standalone `NewTool`, `WithToolObserver`, parallel `WithMaxConcurrentTools`, and `WithReturnToolRequests`.
- [`examples/conversation/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/conversation)
  — manual dispatch with `NewRawTool` + `SendToolResult`.
- [`examples/tool-choice/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/tool-choice)
  — per-turn tool selection policies (C API `1.1+`).
- [`examples/tool-policy/`](https://github.com/vladimirvivien/litertlm-go/tree/main/examples/tool-policy)
  — `ToolPolicyReturnOnError` vs `ToolPolicyInformOnError`.
- [Chat](chat.md) — the multi-turn `Chat` API; tool registration is
  one of its options.
- [Structured output](structured-output.md) — `GenerateData[T]` and
  `GenerateDataMulti[T]` for one-shot structured replies without the
  multi-turn machinery.
