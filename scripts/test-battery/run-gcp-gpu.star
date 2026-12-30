#!/usr/bin/env kite
# run-gcp-gpu.star — Ephemeral GCP Linux NVIDIA L4 validation orchestrator for litertlm-go.
#
# Provisions an Ubuntu 24.04 NVIDIA L4 VM (g2-standard-8, 24 GB VRAM, 32 GB host RAM),
# uploads the working tree and remote Starkite setup/run scripts, installs Starkite on
# the VM, bootstraps drivers/Go/Vulkan, runs the large Gemma 4 GPU matrix and benchmarks,
# and unconditionally deletes the VM, checks for orphaned boot disks, verifies removal,
# and removes the temporary archive before exiting.
#
# Example:
#   kite run ./scripts/test-battery/run-gcp-gpu.star \
#     --sandbox-enabled=false --env-inherit --timeout 4800 \
#     --var project=my-gcp-project
#
#   kite run ./scripts/test-battery/run-gcp-gpu.star \
#     --sandbox-enabled=false --env-inherit --timeout 4800 \
#     --var project=my-gcp-project \
#     --var spot_only=true \
#     --var run_decision_probe=true

DEFAULT_ZONES = [
    "us-east1-c",
    "us-east1-b",
    "us-central1-a",
    "us-central1-b",
    "us-central1-c",
    "us-west1-a",
    "us-west1-b",
    "us-west1-c",
    "us-east4-a",
    "us-east4-c",
    "us-west4-a",
    "us-west4-c",
    "europe-west4-a",
    "europe-west4-b",
    "europe-west4-c",
]

KITE_LINUX_URL = "https://github.com/project-starkite/starkite/releases/latest/download/kite-linux-amd64"

def _fmt_cmd(cmd, args):
    return " ".join([cmd] + args)

def _print_result(res):
    if res.stdout:
        print(res.stdout.rstrip("\n"))
    if res.stderr:
        print(res.stderr.rstrip("\n"))

def _build_create_args(vm_name, project, zone, machine_type, accelerator, image_family, image_project, disk_size_gb, tier):
    args = [
        "--quiet",
        "compute",
        "instances",
        "create",
        vm_name,
        "--project=" + project,
        "--zone=" + zone,
        "--machine-type=" + machine_type,
        "--maintenance-policy=TERMINATE",
        "--image-family=" + image_family,
        "--image-project=" + image_project,
        "--boot-disk-size=" + str(disk_size_gb) + "GB",
        "--boot-disk-auto-delete",
    ]
    if accelerator:
        args.append("--accelerator=" + accelerator)
    if tier == "SPOT":
        args.append("--provisioning-model=SPOT")
        args.append("--instance-termination-action=DELETE")
    return args

def _resource_listed(res, resource_name):
    for line in res.stdout.splitlines():
        parts = line.strip().split()
        if len(parts) > 0 and parts[0] == resource_name:
            return True
    return False

def _resolve_gcloud(gcloud_bin):
    low = gcloud_bin.lower()
    if runtime.platform() == "windows" and (low.endswith(".cmd") or low.endswith(".bat")):
        sdk_root = path(gcloud_bin).parent.parent.resolve()
        gcloud_py = sdk_root / "lib" / "gcloud.py"
        py_bin = ""
        env_py = os.env("CLOUDSDK_PYTHON", "")
        if env_py and path(env_py).is_file():
            py_bin = env_py
        else:
            bundled = sdk_root / "platform" / "bundledpython" / "python.exe"
            if bundled.is_file():
                py_bin = bundled.string
            else:
                py_bin = os.which("python") or os.which("python3") or ""
        if py_bin and gcloud_py.is_file():
            return {
                "bin": py_bin,
                "prefix": ["-S", gcloud_py.string],
                "env": {
                    "CLOUDSDK_ROOT_DIR": sdk_root.string,
                    "PATH": (sdk_root / "bin" / "sdk").string + ";" + os.env("PATH", ""),
                },
            }
    return {"bin": gcloud_bin, "prefix": [], "env": None}

def _gcloud_exec(gc, args, timeout="300s"):
    return os.try_exec(gc["bin"], gc["prefix"] + args, env=gc["env"], timeout=timeout)

def _cleanup_gcp(gc, vm_name, project, zone):
    cleanup_failed = False

    print("=== Deleting GCP VM", vm_name, "in", zone, "===")
    deleted = False
    for attempt in range(1, 4):
        dres = _gcloud_exec(
            gc,
            ["--quiet", "compute", "instances", "delete", vm_name, "--zone=" + zone, "--project=" + project],
            timeout="300s",
        )
        _print_result(dres)
        if dres.ok:
            deleted = True
            break
        err_l = (dres.stderr + "\n" + dres.error).lower()
        if "was not found" in err_l or "not found" in err_l:
            deleted = True
            break
        print("WARN: VM delete attempt", attempt, "failed (exit", str(dres.code) + "); retrying in 10s...")
        if attempt < 3:
            time.sleep("10s")
    if not deleted:
        print("ERROR: failed to delete VM", vm_name, "after 3 attempts.")
        cleanup_failed = True

    print("=== Checking for orphaned boot disk", vm_name, "===")
    ddesc = _gcloud_exec(
        gc,
        ["--quiet", "compute", "disks", "describe", vm_name, "--zone=" + zone, "--project=" + project],
        timeout="60s",
    )
    if ddesc.ok:
        print("WARN: orphaned boot disk detected; deleting", vm_name + "...")
        ddel = _gcloud_exec(
            gc,
            ["--quiet", "compute", "disks", "delete", vm_name, "--zone=" + zone, "--project=" + project],
            timeout="180s",
        )
        _print_result(ddel)
        if not ddel.ok:
            print("ERROR: failed to delete orphaned boot disk", vm_name)
            cleanup_failed = True
    else:
        print("No orphaned boot disk found.")

    print("=== Verifying remaining GCP instances and disks ===")
    ires = _gcloud_exec(gc, ["--quiet", "compute", "instances", "list", "--project=" + project], timeout="60s")
    _print_result(ires)
    if not ires.ok or _resource_listed(ires, vm_name):
        print("ERROR: instance verification failed or", vm_name, "is still listed.")
        cleanup_failed = True

    lres = _gcloud_exec(gc, ["--quiet", "compute", "disks", "list", "--project=" + project], timeout="60s")
    _print_result(lres)
    if not lres.ok or _resource_listed(lres, vm_name):
        print("ERROR: disk verification failed or", vm_name, "is still listed.")
        cleanup_failed = True

    return not cleanup_failed

def main():
    repo_root = var_str("repo_root", cwd())
    project = var_str("project", os.env("GOOGLE_CLOUD_PROJECT", ""))
    vm_name = var_str("vm_name", "litertlm-test-gpu")
    machine_type = var_str("machine_type", "g2-standard-8")
    accelerator = var_str("accelerator", "")
    disk_size_gb = var_int("disk_size_gb", 120)
    image_family = var_str("image_family", "ubuntu-accelerator-2404-amd64-with-nvidia-580")
    image_project = var_str("image_project", "ubuntu-os-accelerator-images")
    zones = var_list("zones", DEFAULT_ZONES)
    spot_only = var_bool("spot_only", False)
    standard_only = var_bool("standard_only", False)
    litertlm_version = var_str("litertlm_version", "v0.21.0")
    c_api_version = var_str("c_api_version", "1.2.0")
    go_version = var_str("go_version", "1.26.2")
    run_decision_probe = var_bool("run_decision_probe", False)
    dry_run = var_bool("dry_run", False)

    if not project:
        print("ERROR: pass --var project=<gcp-project-id> or set GOOGLE_CLOUD_PROJECT.")
        os.exit(2)

    battery_dir = path(repo_root) / "scripts" / "test-battery"
    setup_script = battery_dir / "gcp-gpu-setup.star"
    run_script = battery_dir / "gcp-gpu-run.star"
    if not setup_script.is_file():
        print("ERROR: missing setup script:", setup_script.string)
        os.exit(2)
    if not run_script.is_file():
        print("ERROR: missing run script:", run_script.string)
        os.exit(2)

    if standard_only:
        tiers = ["STANDARD"]
    elif spot_only:
        tiers = ["SPOT"]
    else:
        tiers = ["SPOT", "STANDARD"]

    remote_setup_cmd = (
        "sed -i 's/\\r$//' gcp-gpu-setup.star gcp-gpu-run.star"
        + " && mkdir -p $HOME/.local/bin"
        + " && curl --http1.1 --retry 5 --retry-all-errors -fSL -o $HOME/.local/bin/kite " + KITE_LINUX_URL
        + " && chmod +x $HOME/.local/bin/kite"
        + " && $HOME/.local/bin/kite version"
        + " && $HOME/.local/bin/kite run ./gcp-gpu-setup.star --sandbox-enabled=false --env-inherit --timeout 900 --var go_version=" + go_version
    )
    remote_run_cmd = (
        "$HOME/.local/bin/kite run ./gcp-gpu-run.star --sandbox-enabled=false --env-inherit --timeout 3600"
        + " --var litertlm_version=" + litertlm_version
        + " --var c_api_version=" + c_api_version
        + " --var run_decision_probe=" + ("true" if run_decision_probe else "false")
    )

    if dry_run:
        sample_zone = zones[0] if len(zones) > 0 else "us-east1-c"
        sample_create = _build_create_args(
            vm_name, project, sample_zone, machine_type, accelerator,
            image_family, image_project, disk_size_gb, tiers[0],
        )
        print("=== DRY RUN: litertlm-go GCP GPU Validation ===")
        print("repo_root:          ", repo_root)
        print("project:            ", project)
        print("vm_name:            ", vm_name)
        print("machine_type:       ", machine_type)
        print("accelerator:        ", accelerator if accelerator else "(bundled with machine type)")
        print("image:              ", image_project + "/" + image_family)
        print("disk_size_gb:       ", disk_size_gb)
        print("tiers:              ", tiers)
        print("zones:              ", len(zones), "configured (first:", sample_zone + ")")
        print("litertlm_version:   ", litertlm_version)
        print("c_api_version:      ", c_api_version)
        print("go_version:         ", go_version)
        print("run_decision_probe: ", run_decision_probe)
        print("")
        print("[create]  ", _fmt_cmd("gcloud", sample_create))
        print("[scp]     ", "gcloud --quiet compute scp --zone=" + sample_zone + " --project=" + project + " <archive> " + vm_name + ":litertlm-repo.tar.gz")
        print("[scp]     ", "gcloud --quiet compute scp --zone=" + sample_zone + " --project=" + project + " " + setup_script.string + " " + vm_name + ":gcp-gpu-setup.star")
        print("[scp]     ", "gcloud --quiet compute scp --zone=" + sample_zone + " --project=" + project + " " + run_script.string + " " + vm_name + ":gcp-gpu-run.star")
        print("[setup]   ", "gcloud --quiet compute ssh " + vm_name + " --zone=" + sample_zone + " --project=" + project + " --command=\"" + remote_setup_cmd + "\"")
        print("[run]     ", "gcloud --quiet compute ssh " + vm_name + " --zone=" + sample_zone + " --project=" + project + " --command=\"" + remote_run_cmd + "\"")
        print("[delete]  ", "gcloud --quiet compute instances delete " + vm_name + " --zone=" + sample_zone + " --project=" + project + " (retries=3, orphan disk check + list verification)")
        print("DRY_RUN_OK")
        return

    gcloud_bin = os.which("gcloud")
    if not gcloud_bin:
        print("ERROR: gcloud CLI not found on PATH.")
        os.exit(3)
    gc = _resolve_gcloud(gcloud_bin)
    vres = _gcloud_exec(gc, ["--version"], timeout="30s")
    if not vres.ok:
        _print_result(vres)
        print("ERROR: gcloud pre-flight check failed (exit", str(vres.code) + ")")
        os.exit(3)

    tar_name = "tar.exe" if runtime.platform() == "windows" else "tar"
    tar_bin = os.which(tar_name)
    if not tar_bin:
        print("ERROR:", tar_name, "not found on PATH.")
        os.exit(3)

    tmp_dir = path(os.temp_dir()) / ("litertlm-gcp-" + str(os.pid()) + "-" + str(time.now().unix))
    tmp_dir.mkdir()
    tar_path = tmp_dir / "litertlm-repo.tar.gz"

    created_zone = ""
    exit_code = 0

    print("=== Archiving repository ===")
    tar_res = os.try_exec(
        tar_bin,
        ["-czf", tar_path.string, "--exclude=.jj", "--exclude=.git", "--exclude=.cache", "--exclude=site", "-C", repo_root, "."],
        timeout="180s",
    )
    if not tar_res.ok:
        _print_result(tar_res)
        print("ERROR: failed to archive repository (exit", str(tar_res.code) + ")")
        if tar_path.exists():
            tar_path.try_remove()
        tmp_dir.try_remove()
        os.exit(tar_res.code if tar_res.code != 0 else 4)

    # Provision across tiers and zones.
    for tier in tiers:
        for zone in zones:
            print("Attempting", tier, machine_type, "in", zone + "...")
            create_args = _build_create_args(
                vm_name, project, zone, machine_type, accelerator,
                image_family, image_project, disk_size_gb, tier,
            )
            cres = _gcloud_exec(gc, create_args, timeout="300s")
            if cres.ok:
                created_zone = zone
                print("PROVISIONED", tier, machine_type, "in", created_zone)
                break
        if created_zone:
            break

    if not created_zone:
        print("ERROR: unable to provision", machine_type, "in any configured zone.")
        if tar_path.exists():
            tar_path.try_remove()
        tmp_dir.try_remove()
        os.exit(10)

    # Starlark has no try/finally: every step below uses os.try_exec and updates
    # exit_code so execution always reaches the unconditional teardown block.
    ssh_base = ["--quiet", "compute", "ssh", vm_name, "--zone=" + created_zone, "--project=" + project]
    scp_base = ["--quiet", "compute", "scp", "--zone=" + created_zone, "--project=" + project]

    # 1. Wait for initial SSH readiness.
    ssh_ready = False
    for attempt in range(1, 19):
        sres = _gcloud_exec(gc, ssh_base + ["--command=echo SSH_OK"], timeout="60s")
        if sres.ok:
            print("Initial SSH ready on attempt", attempt)
            ssh_ready = True
            break
        if attempt == 1 or attempt == 6 or attempt == 12 or attempt == 18:
            print("SSH attempt", str(attempt) + "/18 failed (exit", str(sres.code) + ")")
            _print_result(sres)
            if sres.error:
                print("  error:", sres.error)
        time.sleep("10s")
    if not ssh_ready:
        print("ERROR: initial SSH readiness check timed out.")
        exit_code = 11

    # 2. Upload repository archive and Starkite scripts (bare relative remote filenames for Windows pscp.exe).
    if exit_code == 0:
        print("=== Uploading repository archive and scripts ===")
        uploads = [
            (tar_path.string, vm_name + ":litertlm-repo.tar.gz"),
            (setup_script.string, vm_name + ":gcp-gpu-setup.star"),
            (run_script.string, vm_name + ":gcp-gpu-run.star"),
        ]
        for src, dst in uploads:
            ures = _gcloud_exec(gc, scp_base + [src, dst], timeout="300s")
            if not ures.ok:
                _print_result(ures)
                print("ERROR: failed to upload", src)
                exit_code = 12
                break

    # 3. Bootstrap VM (downloads kite-linux-amd64, runs gcp-gpu-setup.star, and reboots).
    if exit_code == 0:
        print("=== Bootstrapping VM via Starkite (reboots at end) ===")
        bres = _gcloud_exec(gc, ssh_base + ["--command=" + remote_setup_cmd], timeout="900s")
        _print_result(bres)
        print("SETUP_SSH_EXIT=" + str(bres.code))
        if "SETUP_COMPLETE_REBOOTING" not in bres.stdout:
            print("ERROR: setup did not reach SETUP_COMPLETE_REBOOTING; skipping remote battery and cleaning up.")
            exit_code = bres.code if bres.code != 0 else 13

    if exit_code == 0:
        print("=== Waiting 45s for reboot ===")
        time.sleep("45s")
        gpu_ready = False
        for attempt in range(1, 19):
            gres = _gcloud_exec(
                gc,
                ssh_base + ["--command=nvidia-smi --query-gpu=name,memory.total --format=csv,noheader"],
                timeout="60s",
            )
            if gres.ok:
                _print_result(gres)
                gpu_ready = True
                break
            if attempt == 1 or attempt == 6 or attempt == 12 or attempt == 18:
                print("Post-reboot GPU/SSH attempt", str(attempt) + "/18 failed (exit", str(gres.code) + ")")
                _print_result(gres)
                if gres.error:
                    print("  error:", gres.error)
            time.sleep("10s")
        if not gpu_ready:
            print("ERROR: post-reboot SSH/GPU readiness check timed out.")
            exit_code = 14

    # 4. Run full remote L4 GPU validation battery via Starkite.
    if exit_code == 0:
        print("=== Running remote L4 GPU validation battery via Starkite ===")
        rres = _gcloud_exec(gc, ssh_base + ["--command=" + remote_run_cmd], timeout="3600s")
        _print_result(rres)
        print("REMOTE_RUN_EXIT=" + str(rres.code))
        if not rres.ok:
            exit_code = rres.code if rres.code != 0 else 1

    # Unconditional cleanup: retry VM delete, remove orphaned boot disk, verify list, remove temp dir.
    cleanup_ok = _cleanup_gcp(gc, vm_name, project, created_zone)

    if tar_path.exists():
        tar_path.try_remove()
    if tmp_dir.exists():
        tmp_dir.try_remove()

    if not cleanup_ok:
        print("ERROR: GCP cleanup verification failed; inspect remaining resources immediately.")
        os.exit(20 if exit_code == 0 else exit_code)

    if exit_code != 0:
        os.exit(exit_code)
