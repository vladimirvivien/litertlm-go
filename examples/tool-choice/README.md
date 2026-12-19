# Per-Turn Tool Choice (`examples/tool-choice`)

Demonstrates OpenAI-style `WithToolChoice` policies (`ToolChoiceAuto`,
`ToolChoiceNone`, `ToolChoiceRequired`, `ToolChoiceFunction`,
`ToolChoiceAllowedTools`) paired with `WithConstrainedDecoding(true)` and
registered Go tools.

Requires LiteRT-LM C API `1.1.0+` (`v0.20.1`). On C API `1.0.0` (`v0.19.1`)
runtimes, `WithToolChoice` returns `litertlm.ErrUnimplemented`.

> [!NOTE]
> Official `v0.20.1+` prebuilt binaries support `ToolChoiceAuto()`. Policies
> other than `"auto"` (`ToolChoiceNone`, `ToolChoiceRequired`,
> `ToolChoiceFunction`, `ToolChoiceAllowedTools`) require compiling LiteRT-LM
> from source with `--define=LITERT_LM_FST_CONSTRAINTS_DISABLED=1`; against
> official prebuilts they return `litertlm.ErrFailedPrecondition`.

## Run

```bash
go run ./examples/tool-choice \
    -get-lib v0.21.0 \
    -model /abs/path/to/model.litertlm
```

Or point at a custom source build:

```bash
go run ./examples/tool-choice \
    -lib /abs/path/to/litertlm-1.1.0-lib \
    -model /abs/path/to/model.litertlm
```
