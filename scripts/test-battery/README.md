# litertlm-go Test Battery Scripts

Cross-platform validation scripts orchestrated with [Starkite](https://github.com/project-starkite/starkite) (`kite`) for running local batteries (Windows GPU / Linux / WSL2 / macOS) and ephemeral GCP Linux NVIDIA L4 validation runs.

## 1. Install Starkite (`kite`) Locally

### Windows (PowerShell)

```powershell
irm https://starkite.run/install.ps1 | iex
kite version
```

### Linux / macOS

```bash
curl -fsSL https://starkite.run/install.sh | PREFIX="$HOME/.local/bin" sh
kite version
```

### Direct Binary Download (Fallback)

Download the prebuilt binary for your platform from [GitHub Releases](https://github.com/project-starkite/starkite/releases) (`kite-linux-amd64`, `kite-darwin-arm64`, `kite-windows-amd64.exe`), place it on your `PATH`, and verify with `kite version`.

## 2. Local Validation (`run-local.star`)

`run-local.star` auto-detects `LITERTLM_TEST_LIB` / `LITERTLM_LIB` (or default `litertlm-go` `v0.21.0` cache paths) and runs selected phases across Windows, Linux/WSL2, or macOS:

```bash
# Default hygiene + short race tests
kite run ./scripts/test-battery/run-local.star \
  --sandbox-enabled=false --env-inherit --timeout 600

# Hygiene + short race tests + ARM64 cross-compile
kite run ./scripts/test-battery/run-local.star \
  --sandbox-enabled=false --env-inherit --timeout 600 \
  --var hygiene=true --var short=true --var cross_compile=true

# Full local matrix + v0.9.x live suite + legacy C API 1.0.0 regression
kite run ./scripts/test-battery/run-local.star \
  --sandbox-enabled=false --env-inherit --timeout 2400 \
  --var all=true \
  --var models_dir=/path/to/models \
  --var feature_model=/path/to/gemma-4-E4B-it.litertlm \
  --var embed_model=/path/to/embeddinggemma-2-text-vision-440m.litertlm \
  --var legacy_lib_dir=/path/to/litertlm-v0.19.1
```

## 3. Ephemeral GCP Linux NVIDIA L4 Validation (`run-gcp-gpu.star`)

`run-gcp-gpu.star` archives the working tree, provisions an ephemeral Ubuntu 24.04 NVIDIA L4 VM (`g2-standard-8`, 24 GB VRAM, 32 GB host RAM, 120 GB boot disk with `--boot-disk-auto-delete`), downloads `kite-linux-amd64` on the VM, runs `gcp-gpu-setup.star` (Go `1.26.2`, NVIDIA 580 GL, LunarG Vulkan 1.4, reboot), verifies `SETUP_COMPLETE_REBOOTING`, runs `gcp-gpu-run.star` (stages `v0.21.0`, downloads the three Gemma 4 GPU models, runs `TestModelMatrix`, `TestLive_V092_GPUArtisanAndEmbeddingOptions`, optional `TestLive_V093_DecisionEngine`, and `examples/benchmarks -backend gpu`), and unconditionally deletes the VM, checks for orphaned boot disks, verifies `instances list` and `disks list`, and removes the temporary archive.

### Preview Commands (Dry Run)

```bash
kite run ./scripts/test-battery/run-gcp-gpu.star \
  --sandbox-enabled=false --env-inherit \
  --var dry_run=true \
  --var project=my-gcp-project
```

### Default Run (`g2-standard-8` NVIDIA L4)

```bash
kite run ./scripts/test-battery/run-gcp-gpu.star \
  --sandbox-enabled=false --env-inherit --timeout 4800 \
  --var project=my-gcp-project
```

### Spot Only + DecisionEngine Probe

```bash
kite run ./scripts/test-battery/run-gcp-gpu.star \
  --sandbox-enabled=false --env-inherit --timeout 4800 \
  --var project=my-gcp-project \
  --var spot_only=true \
  --var run_decision_probe=true
```

### Key Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `project` | `$GOOGLE_CLOUD_PROJECT` | GCP project ID (required). |
| `vm_name` | `litertlm-test-gpu` | Ephemeral VM instance name. |
| `machine_type` | `g2-standard-8` | GCE machine type (bundled NVIDIA L4, 32 GB RAM). |
| `accelerator` | `""` | Optional `--accelerator` flag for non-bundled GPU machine types. |
| `disk_size_gb` | `120` | Boot disk size in GB. |
| `spot_only` | `false` | Fail if no `SPOT` capacity is available instead of falling back to `STANDARD`. |
| `standard_only` | `false` | Skip `SPOT` and provision `STANDARD` on-demand capacity directly. |
| `litertlm_version` | `v0.21.0` | LiteRT-LM release version to stage. |
| `c_api_version` | `1.2.0` | LiteRT-LM C API archive version suffix. |
| `go_version` | `1.26.2` | Go toolchain version installed on the VM. |
| `run_decision_probe` | `false` | Run `TestLive_V093_DecisionEngine` on E4B and 12B GPU. |
| `dry_run` | `false` | Print resolved commands without creating GCP resources. |
