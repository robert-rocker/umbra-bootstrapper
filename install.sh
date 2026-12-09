#!/usr/bin/env bash
# install.sh — thin checksum-verified installer for Umbra (Linux, WSL, Omarchy, macOS; ADR 0050).
# Zero business logic: downloads the verified static `umbra` binary from a release of the public
# mirror (umbra-bootstrapper, M5), links `um` to it, unpacks the release's AI directory (the
# AI-Standard and the Orchestrator) where `umbra ai` finds it, and forwards arguments to `umbra`.
# Nothing here needs a GitHub account: the releases are public.
#
#   UMBRA_VERSION=vX.Y.Z      a release tag (default: the latest)
#   UMBRA_BIN_DIR=dir         where umbra and um go (default ~/.local/bin)
#   UMBRA_DATA_DIR=dir        where ai/ goes (default ${XDG_DATA_HOME:-~/.local/share}/umbra)
#   UMBRA_NO_AI=1             install the binary only
#   UMBRA_REPO=owner/name     another mirror; UMBRA_RELEASE_URL=url overrides the download base
set -euo pipefail

REPO="${UMBRA_REPO:-robert-rocker/umbra-bootstrapper}"
VERSION="${UMBRA_VERSION:-latest}"
BIN_DIR="${UMBRA_BIN_DIR:-$HOME/.local/bin}"
DATA_DIR="${UMBRA_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/umbra}"

detect_os() {
  case "$(uname -s)" in
    Linux)  echo "linux" ;;
    Darwin) echo "darwin" ;;
    *) echo "umbra: unsupported OS $(uname -s)" >&2; exit 1 ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "umbra: unsupported arch $(uname -m)" >&2; exit 1 ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "umbra: need sha256sum or shasum to verify download" >&2
    exit 1
  fi
}

if [ -n "${UMBRA_RELEASE_URL:-}" ]; then
  base_url="$UMBRA_RELEASE_URL"
elif [ "$VERSION" = "latest" ]; then
  base_url="https://github.com/${REPO}/releases/latest/download"
else
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL "${base_url}/checksums.txt" -o "${tmp}/checksums.txt"

# fetch <asset>: download one release asset into $tmp and check it against checksums.txt.
fetch() {
  curl -fsSL "${base_url}/$1" -o "${tmp}/$1"
  local expected actual
  expected="$(awk -v f="$1" '$2 == f || $2 == "*" f {print $1; exit}' "${tmp}/checksums.txt")"
  [ -n "$expected" ] || { echo "umbra: checksum entry missing for $1" >&2; exit 1; }
  actual="$(sha256_file "${tmp}/$1")"
  [ "$actual" = "$expected" ] || { echo "umbra: sha256 mismatch for $1" >&2; exit 1; }
}

# Every asset is checked before anything is installed.
archive="umbra_$(detect_os)_$(detect_arch).tar.gz"
fetch "$archive"
[ "${UMBRA_NO_AI:-0}" = 1 ] || fetch umbra-ai.tar.gz
mkdir -p "$BIN_DIR"
tar -xzf "${tmp}/${archive}" -C "$tmp" umbra
install -m 0755 "${tmp}/umbra" "${BIN_DIR}/umbra"

# `um` is the same binary (ADR 0058). Link it when the name is free or already a link to an
# `umbra`; anything else named `um` belongs to someone else and is left alone.
um="${BIN_DIR}/um"
if [ ! -e "$um" ] && [ ! -L "$um" ] || { [ -L "$um" ] && [ "$(basename "$(readlink "$um")")" = umbra ]; }; then
  ln -sfn umbra "$um"
else
  echo "umbra: ${um} is not Umbra's; left as it is (use umbra)" >&2
fi

# The AI directory replaces the previous one whole, keeping the Python environment uv made in it.
if [ "${UMBRA_NO_AI:-0}" != 1 ]; then
  mkdir -p "$DATA_DIR"
  rm -rf "${DATA_DIR}/ai.new" "${DATA_DIR}/ai.old"
  mkdir "${DATA_DIR}/ai.new"
  tar -xzf "${tmp}/umbra-ai.tar.gz" -C "${DATA_DIR}/ai.new" --strip-components=1 ai
  if [ -d "${DATA_DIR}/ai" ]; then
    [ -d "${DATA_DIR}/ai/.venv" ] && mv "${DATA_DIR}/ai/.venv" "${DATA_DIR}/ai.new/.venv"
    mv "${DATA_DIR}/ai" "${DATA_DIR}/ai.old"
  fi
  mv "${DATA_DIR}/ai.new" "${DATA_DIR}/ai"
  rm -rf "${DATA_DIR}/ai.old"
fi

if [ "$#" -eq 0 ]; then
  exec "${BIN_DIR}/umbra" plan
fi
exec "${BIN_DIR}/umbra" "$@"
