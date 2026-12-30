#!/usr/bin/env kite
# run-local.star — Cross-platform Starkite local validation battery for litertlm-go.
#
# Runs Go hygiene checks, short race tests, ARM64 cross-compiles, multi-model
# matrix tests, v0.9.x live feature tests, and optional C API 1.0.0 (v0.19.1)
# backward-compatibility checks on Windows, Linux/WSL2, or macOS.
#
# Examples:
#   kite run ./scripts/test-battery/run-local.star \
#     --sandbox-enabled=false --env-inherit --timeout 600 \
#     --var hygiene=true --var short=true --var cross_compile=true
#
#   kite run ./scripts/test-battery/run-local.star \
#     --sandbox-enabled=false --env-inherit --timeout 2400 \
#     --var all=true \
#     --var models_dir=/path/to/models \
#     --var feature_model=/path/to/gemma-4-E4B-it.litertlm \
#     --var embed_model=/path/to/embeddinggemma-2-text-vision-440m.litertlm \
#     --var legacy_lib_dir=/path/to/litertlm-v0.19.1

def _print_result(res):
    if res.stdout:
        print(res.stdout.rstrip("\n"))
    if res.stderr:
        print(res.stderr.rstrip("\n"))

def _default_lib_dir():
    plat = runtime.platform()
    if plat == "windows":
        local_app = os.env("LOCALAPPDATA", "")
        if local_app:
            cand = path(local_app) / "litertlm-go" / "lib" / "v0.21.0" / "windows_x86_64"
            if cand.is_dir():
                return cand.string
    else:
        home_dir = os.home()
        if home_dir:
            arch = "arm64" if runtime.arch() == "arm64" else "x86_64"
            os_seg = "macos" if plat == "darwin" else "linux"
            cand = path(home_dir) / ".cache" / "litertlm-go" / "lib" / "v0.21.0" / (os_seg + "_" + arch)
            if cand.is_dir():
                return cand.string
    return ""

def _run_step(cmd, args, cwd, env=None, timeout="300s", dry_run=False):
    if dry_run:
        print("  [dry-run]", cmd, " ".join(args))
        return 0
    res = os.try_exec(cmd, args, cwd=cwd, env=env, timeout=timeout)
    _print_result(res)
    return res.code

def _check_gofmt_s(cwd, env, dry_run=False):
    if dry_run:
        print("  [dry-run] gofmt -s -l .")
        return 0
    res = os.try_exec("gofmt", ["-s", "-l", "."], cwd=cwd, env=env, timeout="120s")
    if not res.ok:
        _print_result(res)
        return res.code if res.code != 0 else 1
    unfmt = res.stdout.strip()
    if unfmt:
        print("Unformatted files:")
        print(unfmt)
        return 1
    return 0

def main():
    repo_root = var_str("repo_root", cwd())
    lib_dir = var_str("lib_dir", os.env("LITERTLM_TEST_LIB", os.env("LITERTLM_LIB", "")))
    if not lib_dir:
        lib_dir = _default_lib_dir()
    models_dir = var_str("models_dir", os.env("LITERTLM_TEST_MODELS_DIR", ""))
    feature_model = var_str("feature_model", os.env("LITERTLM_TEST_MODEL", ""))
    embed_model = var_str("embed_model", os.env("LITERTLM_TEST_EMBED_MODEL", ""))
    legacy_lib_dir = var_str("legacy_lib_dir", "")
    default_backend = "gpu" if runtime.platform() == "windows" else "cpu"
    backend = var_str("backend", os.env("LITERTLM_TEST_BACKEND", default_backend))

    run_all = var_bool("all", False)
    do_hygiene = run_all or var_bool("hygiene", True)
    do_short = run_all or var_bool("short", True)
    do_cross = run_all or var_bool("cross_compile", False)
    dry_run = var_bool("dry_run", False)

    if (models_dir or feature_model) and not lib_dir and not dry_run:
        print("ERROR: provide --var lib_dir=<path> or set LITERTLM_TEST_LIB / LITERTLM_LIB for live tests.")
        os.exit(2)
    if legacy_lib_dir and not feature_model and not dry_run:
        print("ERROR: provide --var feature_model=<path> alongside --var legacy_lib_dir=<path>.")
        os.exit(2)

    llvm_null = "NUL" if runtime.platform() == "windows" else "/dev/null"
    base_env = {"LLVM_PROFILE_FILE": llvm_null}

    results = []
    failed = False

    if do_hygiene:
        print("=== Phase: hygiene ===")
        rc = 0
        for args in [
            ["mod", "tidy"],
            ["fix", "./..."],
            ["fmt", "./..."],
        ]:
            rc = _run_step("go", args, repo_root, env=base_env, dry_run=dry_run)
            if rc != 0:
                break
        if rc == 0:
            rc = _check_gofmt_s(repo_root, base_env, dry_run=dry_run)
        if rc == 0:
            rc = _run_step("go", ["vet", "./..."], repo_root, env=base_env, dry_run=dry_run)
        if rc == 0 and os.which("staticcheck"):
            rc = _run_step("staticcheck", ["./..."], repo_root, env=base_env, timeout="300s", dry_run=dry_run)
        if rc == 0 and os.which("golangci-lint"):
            rc = _run_step("golangci-lint", ["run", "./..."], repo_root, env=base_env, timeout="300s", dry_run=dry_run)
        if rc == 0:
            rc = _run_step("go", ["build", "./..."], repo_root, env=base_env, dry_run=dry_run)
        results.append(("hygiene", rc))
        if rc != 0:
            failed = True

    if do_short:
        print("=== Phase: short (go test -race -short -timeout 60s ./...) ===")
        rc = _run_step(
            "go",
            ["test", "-race", "-short", "-timeout", "60s", "./..."],
            repo_root,
            env=base_env,
            timeout="180s",
            dry_run=dry_run,
        )
        results.append(("short", rc))
        if rc != 0:
            failed = True

    if do_cross:
        print("=== Phase: cross_compile (CGO_ENABLED=0 arm64) ===")
        rc = 0
        for target_os in ["windows", "linux", "darwin"]:
            print("cross-compile " + target_os + "/arm64")
            c_env = dict(base_env)
            c_env["CGO_ENABLED"] = "0"
            c_env["GOOS"] = target_os
            c_env["GOARCH"] = "arm64"
            rc = _run_step("go", ["build", "./pkg/..."], repo_root, env=c_env, timeout="180s", dry_run=dry_run)
            if rc != 0:
                break
        results.append(("cross_compile", rc))
        if rc != 0:
            failed = True

    if models_dir:
        name = "matrix_" + backend
        print("=== Phase: " + name + " (" + models_dir + ") ===")
        mat_env = dict(base_env)
        mat_env["LITERTLM_TEST_LIB"] = lib_dir
        mat_env["LITERTLM_TEST_MODELS_DIR"] = models_dir
        mat_env["LITERTLM_TEST_BACKEND"] = backend
        mat_env["LITERTLM_TEST_MODEL"] = ""
        mat_env["LITERTLM_TEST_REQUIRE_LIVE"] = ""
        rc = _run_step(
            "go",
            ["test", "-race", "-v", "-timeout", "20m", "-run", "TestModelMatrix", "./pkg/litertlm"],
            repo_root,
            env=mat_env,
            timeout="1320s",
            dry_run=dry_run,
        )
        results.append((name, rc))
        if rc != 0:
            failed = True

    if feature_model:
        name = "suite_" + backend
        print("=== Phase: " + name + " (" + feature_model + ") ===")
        suite_env = dict(base_env)
        suite_env["LITERTLM_TEST_LIB"] = lib_dir
        suite_env["LITERTLM_TEST_MODELS_DIR"] = ""
        suite_env["LITERTLM_TEST_MODEL"] = feature_model
        suite_env["LITERTLM_TEST_BACKEND"] = backend
        suite_env["LITERTLM_TEST_REQUIRE_LIVE"] = "1"
        run_pattern = "TestLive_V093_|TestLive_V092_|TestLive_V091_|TestLive_V021_"
        if embed_model:
            suite_env["LITERTLM_TEST_EMBED_MODEL"] = embed_model
            run_pattern += "|TestLive_Phase3a_EmbeddingClientEndToEnd"
        else:
            suite_env["LITERTLM_TEST_EMBED_MODEL"] = ""
        rc = _run_step(
            "go",
            ["test", "-race", "-v", "-timeout", "10m", "-run", run_pattern, "./pkg/litertlm"],
            repo_root,
            env=suite_env,
            timeout="720s",
            dry_run=dry_run,
        )
        results.append((name, rc))
        if rc != 0:
            failed = True

    if legacy_lib_dir:
        print("=== Phase: legacy_cpu (" + legacy_lib_dir + ") ===")
        leg_env = dict(base_env)
        leg_env["LITERTLM_TEST_LIB"] = legacy_lib_dir
        leg_env["LITERTLM_TEST_MODELS_DIR"] = ""
        leg_env["LITERTLM_TEST_MODEL"] = feature_model
        leg_env["LITERTLM_TEST_BACKEND"] = "cpu"
        leg_env["LITERTLM_TEST_REQUIRE_LIVE"] = "1"
        leg_env["LITERTLM_TEST_EMBED_MODEL"] = embed_model if embed_model else ""
        rc = _run_step(
            "go",
            ["test", "-race", "-v", "-timeout", "5m", "-run", "TestLive_V093_|TestLive_V092_|TestLive_V021_", "./pkg/litertlm"],
            repo_root,
            env=leg_env,
            timeout="420s",
            dry_run=dry_run,
        )
        results.append(("legacy_cpu", rc))
        if rc != 0:
            failed = True

    if len(results) == 0:
        print("No phases selected. Pass --var hygiene=true, short=true, cross_compile=true, models_dir=..., feature_model=..., or legacy_lib_dir=...")
        return

    summary = " ".join([name + "=" + str(code) for name, code in results])
    print("LOCAL_SUMMARY " + summary)
    if failed:
        os.exit(1)
