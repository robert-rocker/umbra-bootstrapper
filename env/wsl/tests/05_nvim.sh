#!/usr/bin/env bash
# 05_nvim.sh — Neovim is new enough for the Umbra config and starts without errors. `Lazy! sync`
# exits 0 even when a plugin fails to load (telescope.nvim on Ubuntu 24.04's nvim 0.9.5), so the
# version and the startup output are checked too.
set -euo pipefail

min="${UM_NVIM_MIN:-0.11}"
ver="$(nvim --version | sed -n '1s/^NVIM v\([0-9][0-9.]*\).*/\1/p')"
if [ "$(printf '%s\n%s\n' "$min" "$ver" | sort -V | head -n 1)" != "$min" ] || [ -z "$ver" ]; then
  echo "Neovim ${ver:-?} at $(command -v nvim) is older than $min, which the Umbra config needs." >&2
  exit 1
fi

nvim --headless "+Lazy! sync" +qa

out="$(nvim --headless +qa 2>&1)" || {
  printf '%s\n' "$out" >&2
  echo "Neovim exited non-zero at startup." >&2
  exit 1
}
if grep -q -E 'Error detected while processing|E5113|Error while calling lua chunk' <<<"$out"; then
  printf '%s\n' "$out" >&2
  echo "Neovim printed errors at startup (above)." >&2
  exit 1
fi
