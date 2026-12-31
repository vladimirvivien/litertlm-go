#!/usr/bin/env kite
# gcp-gpu-setup.star — Bootstraps an Ubuntu 24.04 GCP NVIDIA L4 VM for litertlm-go GPU testing.
#
# Expects $HOME/litertlm-repo.tar.gz to be uploaded before execution.
# Stages everything under $HOME/l4-test (never /tmp, which clears on reboot).

def _print_result(res):
    if res.stdout:
        print(res.stdout.rstrip("\n"))
    if res.stderr:
        print(res.stderr.rstrip("\n"))

def _must_sh(sh, label, script):
    print("=== " + label + " ===")
    res = sh.try_exec(script)
    _print_result(res)
    if not res.ok:
        print("ERROR:", label, "failed (exit", str(res.code) + ")")
        if res.error:
            print(res.error)
        os.exit(res.code if res.code != 0 else 1)

def main():
    go_version = var_str("go_version", "1.26.2")

    home_dir = os.home()
    work_dir = path(home_dir) / "l4-test"
    repo_dir = work_dir / "repo"
    lib_dir = work_dir / "lib"
    model_dir = work_dir / "models"
    tar_path = path(home_dir) / "litertlm-repo.tar.gz"

    sh = os.bash(env={"DEBIAN_FRONTEND": "noninteractive"}, timeout="600s")

    _must_sh(
        sh,
        "Creating workspace directories",
        "mkdir -p '" + repo_dir.string + "' '" + lib_dir.string + "' '" + model_dir.string + "'",
    )

    if tar_path.is_file():
        _must_sh(
            sh,
            "Extracting repository archive",
            "tar -xzf '" + tar_path.string + "' -C '" + repo_dir.string + "'",
        )

    _must_sh(
        sh,
        "Installing build dependencies",
        "\n".join([
            "set -euo pipefail",
            "if ! sudo apt-get update -qq; then",
            "  echo 'WARN: default GCE Ubuntu mirror failed; falling back to archive.ubuntu.com'",
            "  for f in /etc/apt/sources.list /etc/apt/sources.list.d/*.sources /etc/apt/sources.list.d/*.list; do",
            "    if [ -f \"$f\" ]; then",
            "      sudo sed -i -E 's|https?://[a-z0-9-]+\\.gce\\.archive\\.ubuntu\\.com/ubuntu|http://archive.ubuntu.com/ubuntu|g' \"$f\"",
            "    fi",
            "  done",
            "  sudo apt-get update -qq",
            "fi",
            "sudo apt-get install -y -qq build-essential unzip curl ca-certificates gnupg wget",
        ]),
    )

    _must_sh(
        sh,
        "Installing Go " + go_version,
        "\n".join([
            "set -euo pipefail",
            "curl --http1.1 --retry 5 --retry-all-errors -fSL -o \"$HOME/go" + go_version + ".tar.gz\" \"https://go.dev/dl/go" + go_version + ".linux-amd64.tar.gz\"",
            "sudo rm -rf /usr/local/go",
            "sudo tar -C /usr/local -xzf \"$HOME/go" + go_version + ".tar.gz\"",
            "rm -f \"$HOME/go" + go_version + ".tar.gz\"",
            "/usr/local/go/bin/go version",
        ]),
    )

    _must_sh(
        sh,
        "Installing NVIDIA 580-server GL and LunarG Vulkan 1.4",
        "\n".join([
            "set -euo pipefail",
            "sudo apt-get install -y -qq libnvidia-gl-580-server libegl1 libglx0 libopengl0",
            "curl --http1.1 --retry 5 --retry-all-errors -fSL \"https://packages.lunarg.com/lunarg-signing-key-pub.asc\" | sudo tee /etc/apt/trusted.gpg.d/lunarg.asc > /dev/null",
            "curl --http1.1 --retry 5 --retry-all-errors -fSL \"https://packages.lunarg.com/vulkan/lunarg-vulkan-noble.list\" | sudo tee /etc/apt/sources.list.d/lunarg-vulkan-noble.list > /dev/null",
            "sudo apt-get update -qq",
            "sudo apt-get install -y -qq libvulkan1 vulkan-tools",
            "which vulkaninfo",
            "vulkaninfo --version | head -n 5 || true",
        ]),
    )

    _must_sh(
        sh,
        "Enabling nvidia-drm modeset=1",
        "\n".join([
            "set -euo pipefail",
            "echo 'options nvidia-drm modeset=1' | sudo tee /etc/modprobe.d/nvidia-drm.conf > /dev/null",
            "sudo update-initramfs -u",
        ]),
    )

    print("SETUP_COMPLETE_REBOOTING")

    # Detach reboot briefly so stdout flushes over SSH before sshd shuts down.
    rres = sh.try_exec("sudo setsid -f sh -c 'sleep 2 && systemctl reboot' </dev/null >/dev/null 2>&1")
    if not rres.ok:
        os.try_exec("sudo", ["systemctl", "reboot"], timeout="30s")
