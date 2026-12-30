# Per-Turn Tool Choice (`examples/tool-choice`)

Demonstrates OpenAI-style `WithToolChoice` policies (`ToolChoiceAuto`,
`ToolChoiceNone`, `ToolChoiceRequired`, `ToolChoiceFunction`,
`ToolChoiceAllowedTools`) paired with `WithConstrainedDecoding(true)` and
registered Go tools.

Requires LiteRT-LM C API `1.1.0+` (`v0.20.1+`). On C API `1.0.0` (`v0.19.1`)
runtimes, `WithToolChoice` returns `litertlm.ErrUnimplemented`.

> [!NOTE]
> Starting in LiteRT-LM `v0.21.0` (`C API 1.2.0`), LLGuidance is the default
> tool-calling constraint backend in official prebuilt binaries. On older
> `v0.20.x` prebuilt binaries, only `ToolChoiceAuto()` is enabled and policies
> other than `"auto"` (`ToolChoiceNone`, `ToolChoiceRequired`,
> `ToolChoiceFunction`, `ToolChoiceAllowedTools`) return
> `litertlm.ErrFailedPrecondition` unless compiled from source with
> `--define=LITERT_LM_FST_CONSTRAINTS_DISABLED=1`.

## Run

```bash
go run ./examples/tool-choice \
    -get-lib v0.21.0 \
    -model /abs/path/to/model.litertlm
```

Or point at an existing local library directory:

```bash
go run ./examples/tool-choice \
    -lib /abs/path/to/litertlm-lib \
    -model /abs/path/to/model.litertlm
```
