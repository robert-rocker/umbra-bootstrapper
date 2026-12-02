#!/usr/bin/env bash
set -euo pipefail

SOURCE_PATH="${BASH_SOURCE[0]:-${0:-}}"
if [ -z "$SOURCE_PATH" ]; then
  SOURCE_PATH="$PWD"
fi
SCRIPT_DIR="$(cd -- "$(dirname "$SOURCE_PATH")" && pwd)"
# shellcheck disable=SC1091
source "$SCRIPT_DIR/common.sh"

# The Umbra config's plugins need Neovim 0.11 (telescope.nvim refuses older at startup), and
# Ubuntu 24.04's apt has 0.9.5. Below it, Ubuntu gets the pinned upstream release instead
# (pin-downloads, ADR 0006: its sha256 is in install/checksums.sha256). The doctor, 05_nvim.sh,
# checks the same minimum.
UM_NVIM_MIN="${UM_NVIM_MIN:-0.11}"
UM_NVIM_VERSION="${UM_NVIM_VERSION:-0.12.6}"

# nvim_version: "0.9.5" for the nvim on PATH; empty without one.
nvim_version() {
  command -v nvim >/dev/null 2>&1 || return 0
  nvim --version 2>/dev/null | sed -n '1s/^NVIM v\([0-9][0-9.]*\).*/\1/p'
}

# version_ge <a> <b>: true when version a is b or newer.
version_ge() {
  [ "$(printf '%s\n%s\n' "$2" "$1" | sort -V | head -n 1)" = "$2" ]
}

# install_nvim_release: the pinned release, unpacked to ~/.local/opt/nvim-<version> (it needs its
# lib/ and share/ beside bin/) and linked as ~/.local/bin/nvim, which comes before /usr/bin on PATH.
install_nvim_release() {
  local arch url sha tmp dest="$HOME/.local/opt/nvim-$UM_NVIM_VERSION"
  case "$(detect_arch)" in
    arm64) arch=arm64 ;;
    *) arch=x86_64 ;;
  esac
  url="https://github.com/neovim/neovim/releases/download/v$UM_NVIM_VERSION/nvim-linux-$arch.tar.gz"
  sha="$(pinned_sha256 "$url")"
  [ -n "$sha" ] || die "No pinned sha256 for $url; refusing to install Neovim."
  log_info "Installing Neovim $UM_NVIM_VERSION from $url"
  tmp="$(mktemp -d)"
  if ! curl -fsSL -o "$tmp/asset" "$url"; then
    rm -rf "$tmp"
    die "Neovim download failed: $url"
  fi
  if ! verify_sha256 "$tmp/asset" "$sha"; then
    rm -rf "$tmp"
    die "sha256 mismatch for $url; refusing to install Neovim."
  fi
  mkdir -p "$tmp/x"
  if ! tar -xz -C "$tmp/x" -f "$tmp/asset" || [ ! -x "$tmp/x/nvim-linux-$arch/bin/nvim" ]; then
    rm -rf "$tmp"
    die "Unpacking failed, or no bin/nvim in $url"
  fi
  mkdir -p "$HOME/.local/opt" "$HOME/.local/bin"
  rm -rf "$dest"
  mv "$tmp/x/nvim-linux-$arch" "$dest"
  rm -rf "$tmp"
  ln -sfn "$dest/bin/nvim" "$HOME/.local/bin/nvim"
  hash -r
  log_info "Neovim $UM_NVIM_VERSION installed to ~/.local/opt/nvim-$UM_NVIM_VERSION (~/.local/bin/nvim)."
}

install_nvim() {
  log_step "Phase 5: Neovim"

  case "${UM_OS:-}" in
    ubuntu)
      local have
      have="$(nvim_version)"
      if [ -z "$have" ] || ! version_ge "$have" "$UM_NVIM_MIN"; then
        [ -z "$have" ] || log_info "Neovim $have is older than $UM_NVIM_MIN, which the Umbra config needs."
        install_nvim_release
      fi
      ;;
    arch) ensure_cmd nvim || run_priv pacman -S --noconfirm --needed neovim ;;
    *) ensure_cmd nvim || die "Unknown OS for neovim install" ;;
  esac

  # chezmoi-unlink (ADR 0006): ~/.config/nvim is deployed by chezmoi.
  log_info "Neovim installed (config: ~/.config/nvim, managed by chezmoi)."
}

if [ "${1:-}" = "--run" ]; then
  install_nvim
fi
