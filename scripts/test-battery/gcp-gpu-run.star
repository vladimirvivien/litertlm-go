#!/usr/bin/env kite
# gcp-gpu-run.star — Remote GPU validation battery runner for litertlm-go on GCP Linux.
#
# Downloads LiteRT-LM linux_x86_64 prebuilts and large Gemma 4 GPU models, then runs
# TestModelMatrix, GPU Artisan option tests, optional DecisionEngine probes, and
# GPU benchmarks on an NVIDIA L4 VM.

MODELS = [
    (
        "gemma-4-E4B-it-gpu.litertlm",
        "https://huggingface.co/litert-community/gemma-4-E4B-it-litert-lm/resolve/main/gemma-4-E4B-it-gpu.litertlm",
        3000000000,
    ),
    (
        "gemma-4-12B-it-gpu.litertlm",
        "https://huggingface.co/litert-community/gemma-4-12B-it-litert-lm/resolve/main/gemma-4-12B-it-gpu.litertlm",
        6000000000,
    ),
    (
        "gemma-4-26B-A4B-it-gpu.litertlm",
        "https://huggingface.co/litert-community/gemma-4-26B-A4B-it-litert-lm/resolve/main/gemma-4-26B-A4B-it-gpu.litertlm",
        15500000000,
    ),
]

def _print_result(res):
    if res.stdout:
        print(res.stdout.rstrip("\n"))
    if res.stderr:
        print(res.stderr.rstrip("\n"))

def _run_step(cmd, args, cwd, env=None, timeout="900s"):
    res = os.try_exec(cmd, args, cwd=cwd, env=env, timeout=timeout)
    _print_result(res)
    return res.code

def _must_sh(sh, label, script, exit_code=3):
    print("=== " + label + " ===")
    res = sh.try_exec(script)
    _print_result(res)
    if not res.ok:
        print("ERROR:", label, "failed (exit", str(res.code) + ")")
        if res.error:
            print(res.error)
        os.exit(exit_code)

def main():
    litertlm_version = var_str("litertlm_version", "v0.21.0")
    c_api_version = var_str("c_api_version", "1.2.0")
    run_decision_probe = var_bool("run_decision_probe", False)

    home_dir = os.home()
    work_dir = path(home_dir) / "l4-test"
    repo_dir = work_dir / "repo"
    lib_dir = work_dir / "lib"
    model_dir = work_dir / "models"
    mres = os.try_exec("mkdir", ["-p", lib_dir.string, model_dir.string], timeout="30s")
    if not mres.ok:
        _print_result(mres)
        print("ERROR: failed to create workspace directories")
        os.exit(2)

    path_env = "/usr/local/go/bin:" + home_dir + "/go/bin:" + os.env("PATH", "/usr/bin:/bin")
    os.setenv("PATH", path_env)
    go_bin = "/usr/local/go/bin/go" if path("/usr/local/go/bin/go").is_file() else "go"
    base_env = {
        "PATH": path_env,
        "LLVM_PROFILE_FILE": "/dev/null",
        "VK_DRIVER_FILES": "/usr/share/vulkan/icd.d/nvidia_icd.json",
    }
    sh = os.bash(env=base_env, timeout="1800s")

    print("=== GPU & Vulkan verification ===")
    nres = os.try_exec("nvidia-smi", [], env=base_env, timeout="60s")
    _print_result(nres)
    if not nres.ok:
        print("NVIDIA_SMI_FAILED")
        os.exit(2)

    vres = os.try_exec("vulkaninfo", ["--summary"], env=base_env, timeout="60s")
    _print_result(vres)
    if not vres.ok:
        print("VULKAN_SUMMARY_FAILED")
        os.exit(2)

    _print_result(os.try_exec("free", ["-h"], env=base_env, timeout="30s"))
    _print_result(os.try_exec("df", ["-h", home_dir], env=base_env, timeout="30s"))

    c_api_url = "https://github.com/google-ai-edge/LiteRT-LM/releases/download/" + litertlm_version + "/litert_lm_c_api-" + c_api_version + ".zip"
    _must_sh(
        sh,
        "Staging LiteRT-LM " + litertlm_version + " linux_x86_64",
        "\n".join([
            "set -euo pipefail",
            "if [ ! -s '" + lib_dir.string + "/liblitert-lm.so' ]; then",
            "  curl --http1.1 --retry 5 --retry-all-errors -fSL -o '" + work_dir.string + "/c_api.zip' '" + c_api_url + "'",
            "  unzip -o -j '" + work_dir.string + "/c_api.zip' 'lib/linux_x86_64/liblitert-lm.so' -d '" + lib_dir.string + "'",
            "  rm -f '" + work_dir.string + "/c_api.zip'",
            "fi",
            "ls -lh '" + lib_dir.string + "/liblitert-lm.so'",
        ]),
        exit_code=3,
    )

    for name, url, min_bytes in MODELS:
        dest = (model_dir / name).string
        _must_sh(
            sh,
            "Downloading " + name,
            "\n".join([
                "set -euo pipefail",
                "curl --http1.1 --retry 5 --retry-all-errors -fSL -C - -o '" + dest + "' '" + url + "'",
                "sz=$(stat -c%s '" + dest + "')",
                "echo '" + name + " size='\"$sz\"' bytes'",
                "if [ \"$sz\" -lt " + str(min_bytes) + " ]; then",
                "  echo 'ERROR: " + name + " smaller than expected ('\"$sz\"' < " + str(min_bytes) + ")' >&2",
                "  exit 3",
                "fi",
            ]),
            exit_code=3,
        )

    print("=== 1. TestModelMatrix (GPU: E4B, 12B, 26B-A4B) ===")
    mat_env = dict(base_env)
    mat_env["LITERTLM_TEST_LIB"] = lib_dir.string
    mat_env["LITERTLM_TEST_MODELS_DIR"] = model_dir.string
    mat_env["LITERTLM_TEST_BACKEND"] = "gpu"
    rc_mat = _run_step(
        go_bin,
        ["test", "-race", "-v", "-timeout", "20m", "-run", "TestModelMatrix", "./pkg/litertlm"],
        cwd=repo_dir.string,
        env=mat_env,
        timeout="1320s",
    )
    print("RC_MAT=" + str(rc_mat))

    print("=== 2a. TestLive_V092_GPUArtisanAndEmbeddingOptions (12B GPU) ===")
    env_12b = dict(base_env)
    env_12b["LITERTLM_TEST_LIB"] = lib_dir.string
    env_12b["LITERTLM_TEST_MODEL"] = (model_dir / "gemma-4-12B-it-gpu.litertlm").string
    env_12b["LITERTLM_TEST_BACKEND"] = "gpu"
    rc_v092_12b = _run_step(
        go_bin,
        ["test", "-race", "-v", "-timeout", "10m", "-run", "TestLive_V092_GPUArtisanAndEmbeddingOptions", "./pkg/litertlm"],
        cwd=repo_dir.string,
        env=env_12b,
        timeout="720s",
    )
    print("RC_V092_12B=" + str(rc_v092_12b))

    print("=== 2b. TestLive_V092_GPUArtisanAndEmbeddingOptions (26B-A4B GPU) ===")
    env_26b = dict(base_env)
    env_26b["LITERTLM_TEST_LIB"] = lib_dir.string
    env_26b["LITERTLM_TEST_MODEL"] = (model_dir / "gemma-4-26B-A4B-it-gpu.litertlm").string
    env_26b["LITERTLM_TEST_BACKEND"] = "gpu"
    rc_v092_26b = _run_step(
        go_bin,
        ["test", "-race", "-v", "-timeout", "15m", "-run", "TestLive_V092_GPUArtisanAndEmbeddingOptions", "./pkg/litertlm"],
        cwd=repo_dir.string,
        env=env_26b,
        timeout="1020s",
    )
    print("RC_V092_26B=" + str(rc_v092_26b))

    rc_v093_e4b = "skip"
    rc_v093_12b = "skip"
    if run_decision_probe:
        print("=== 3a. TestLive_V093_DecisionEngine probe (E4B GPU) ===")
        env_e4b = dict(base_env)
        env_e4b["LITERTLM_TEST_LIB"] = lib_dir.string
        env_e4b["LITERTLM_TEST_MODEL"] = (model_dir / "gemma-4-E4B-it-gpu.litertlm").string
        env_e4b["LITERTLM_TEST_BACKEND"] = "gpu"
        rc_v093_e4b = str(_run_step(
            go_bin,
            ["test", "-race", "-v", "-timeout", "10m", "-run", "TestLive_V093_DecisionEngine", "./pkg/litertlm"],
            cwd=repo_dir.string,
            env=env_e4b,
            timeout="720s",
        ))
        print("RC_V093_E4B=" + rc_v093_e4b)

        print("=== 3b. TestLive_V093_DecisionEngine probe (12B GPU) ===")
        rc_v093_12b = str(_run_step(
            go_bin,
            ["test", "-race", "-v", "-timeout", "10m", "-run", "TestLive_V093_DecisionEngine", "./pkg/litertlm"],
            cwd=repo_dir.string,
            env=env_12b,
            timeout="720s",
        ))
        print("RC_V093_12B=" + rc_v093_12b)

    print("=== 4. examples/benchmarks -backend gpu (E4B, 12B, 26B-A4B) ===")
    rc_bench = 0
    for name, _, _ in MODELS:
        print("--- benchmark: " + name + " ---")
        rc = _run_step(
            go_bin,
            ["run", "./examples/benchmarks", "-lib", lib_dir.string, "-model", (model_dir / name).string, "-backend", "gpu"],
            cwd=repo_dir.string,
            env=base_env,
            timeout="600s",
        )
        print("RC_BENCH_" + name + "=" + str(rc))
        if rc != 0:
            rc_bench = 1

    summary = (
        "GCP_GPU_SUMMARY"
        + " mat=" + str(rc_mat)
        + " v092_12b=" + str(rc_v092_12b)
        + " v092_26b=" + str(rc_v092_26b)
        + " v093_e4b=" + rc_v093_e4b
        + " v093_12b=" + rc_v093_12b
        + " bench=" + str(rc_bench)
    )
    print(summary)

    if rc_mat != 0 or rc_v092_12b != 0 or rc_v092_26b != 0 or rc_bench != 0:
        os.exit(1)
