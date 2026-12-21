#!/usr/bin/env bash
# Bootstraps an Ubuntu 24.04 GCP NVIDIA L4 VM for litertlm-go GPU testing.
# Expects $HOME/litertlm-repo.tar.gz to be uploaded before execution.
# Stages everything under $HOME/l4-test (never /tmp, which clears on reboot).

set -euo pipefail
export DEBIAN_FRONTEND=noninteractive

GO_VERSION="${GO_VERSION:-1.26.2}"
WORK_DIR="$HOME/l4-test"

mkdir -p "$WORK_DIR/repo" "$WORK_DIR/lib" "$WORK_DIR/models"
if [ -f "$HOME/litertlm-repo.tar.gz" ]; then
  tar -xzf "$HOME/litertlm-repo.tar.gz" -C "$WORK_DIR/repo"
fi

echo "=== Installing Go ${GO_VERSION} and build dependencies ==="
sudo apt-get update -qq
sudo apt-get install -y -qq build-essential unzip curl ca-certificates gnupg wget
curl --http1.1 --retry 5 --retry-all-errors -fSL \
  -o "$HOME/go${GO_VERSION}.tar.gz" \
  "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz"
sudo rm -rf /usr/local/go
sudo tar -C /usr/local -xzf "$HOME/go${GO_VERSION}.tar.gz"
rm -f "$HOME/go${GO_VERSION}.tar.gz"
/usr/local/go/bin/go version

echo "=== Installing NVIDIA 580-server GL and LunarG Vulkan 1.4 ==="
sudo apt-get install -y -qq libnvidia-gl-580-server libegl1 libglx0 libopengl0
curl --http1.1 --retry 5 --retry-all-errors -fSL \
  "https://packages.lunarg.com/lunarg-signing-key-pub.asc" \
  | sudo tee /etc/apt/trusted.gpg.d/lunarg.asc > /dev/null
curl --http1.1 --retry 5 --retry-all-errors -fSL \
  "https://packages.lunarg.com/vulkan/lunarg-vulkan-noble.list" \
  | sudo tee /etc/apt/sources.list.d/lunarg-vulkan-noble.list > /dev/null
sudo apt-get update -qq
sudo apt-get install -y -qq libvulkan1 vulkan-tools
which vulkaninfo
vulkaninfo --version | head -n 5 || true

echo "options nvidia-drm modeset=1" | sudo tee /etc/modprobe.d/nvidia-drm.conf > /dev/null
sudo update-initramfs -u

echo "SETUP_COMPLETE_REBOOTING"
sudo systemctl reboot || true
