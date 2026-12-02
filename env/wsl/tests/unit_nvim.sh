#!/usr/bin/env bash
# unit_nvim.sh — Neovim new enough for the Umbra config (telescope.nvim needs 0.11; Ubuntu 24.04's
# apt has 0.9.5). install/nvim.sh brings the pinned upstream release on Ubuntu when nvim is missing
# or older, checked against install/checksums.sha256; the doctor (05_nvim.sh) fails on an old nvim
# and on errors at startup. nvim, curl, apt and pacman are fakes; nothing is downloaded.
# shellcheck disable=SC1090,SC1091,SC2016,SC2034,SC2317,SC2329 # the fakes are called by the sourced script
set -uo pipefail

TESTS="$(cd -- "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ENV_DIR="$(cd -- "$TESTS/.." && pwd)"
fails=0
pass=0
expect() {
  if (eval "$2"); then echo "  ok   $1"; pass=$((pass + 1)); else echo "  FAIL $1"; fails=$((fails + 1)); fi
}

t="$(mktemp -d)"
trap 'rm -rf "$t"' EXIT
log="$t/calls"
# The base system without its own nvim (this machine may have one): /usr/bin's tools, linked.
mkdir -p "$t/base"
for f in /usr/bin/* /bin/*; do
  n="${f##*/}"
  [ "$n" = nvim ] || [ -e "$t/base/$n" ] || ln -s "$f" "$t/base/$n"
done
BASE="$t/base"
URL="https://github.com/neovim/neovim/releases/download/v0.12.6/nvim-linux-x86_64.tar.gz"

# A fake upstream tarball: nvim-linux-x86_64/bin/nvim that reports 0.12.6.
mkdir -p "$t/rel/nvim-linux-x86_64/bin" "$t/rel/nvim-linux-x86_64/share/nvim/runtime"
printf '#!/bin/sh\n[ "$1" = --version ] && echo "NVIM v0.12.6"\nexit 0\n' >"$t/rel/nvim-linux-x86_64/bin/nvim"
chmod +x "$t/rel/nvim-linux-x86_64/bin/nvim"
tar -czf "$t/nvim.tgz" -C "$t/rel" nvim-linux-x86_64
printf '%s  %s\n' "$(sha256sum "$t/nvim.tgz" | cut -d' ' -f1)" "$URL" >"$t/checksums.good"
printf '%s  %s\n' "0000000000000000000000000000000000000000000000000000000000000000" "$URL" >"$t/checksums.bad"

# fake_nvim <version|none>: the nvim found on PATH before the install (/usr/bin's, from apt).
fake_nvim() {
  rm -rf "$t/sys" && mkdir -p "$t/sys"
  [ "$1" = none ] && return 0
  printf '#!/bin/sh\n[ "$1" = --version ] && echo "NVIM v%s"\nexit 0\n' "$1" >"$t/sys/nvim"
  chmod +x "$t/sys/nvim"
}

# run_install <os> <checksums>: install_nvim with the fakes; calls go to $log, output to $t/out.
run_install() {
  : >"$log"
  rm -rf "${t:?}/home"
  mkdir -p "$t/home"
  (
    export UM_OS="$1" UM_ENV_DIR="$ENV_DIR" UM_CHECKSUMS="$t/checksums.$2" HOME="$t/home"
    export PATH="$t/home/.local/bin:$t/sys:$BASE"
    source "$ENV_DIR/install/nvim.sh"
    run_priv() { echo "priv $*" >>"$log"; }
    detect_arch() { echo amd64; }
    curl() {
      local out="" a
      while [ $# -gt 0 ]; do
        a="$1"; shift
        case "$a" in -o) out="$1"; shift ;; -*) ;; *) echo "curl $a" >>"$log" ;; esac
      done
      cp "$t/nvim.tgz" "$out"
    }
    install_nvim
  ) >"$t/out" 2>&1
}
installed() { [ -L "$t/home/.local/bin/nvim" ] && [ "$("$t/home/.local/bin/nvim" --version)" = "NVIM v0.12.6" ]; }

echo "# nvim.sh: Ubuntu"
fake_nvim 0.9.5
run_install ubuntu good; rc=$?
expect "apt's 0.9.5: the pinned 0.12.6 release is installed, exit 0" '[ $rc = 0 ] && installed'
expect "downloaded from the pinned URL" 'grep -qx "curl $URL" "$log"'
expect "under ~/.local/opt, linked from ~/.local/bin" '[ "$(readlink "$t/home/.local/bin/nvim")" = "$t/home/.local/opt/nvim-0.12.6/bin/nvim" ] && [ -d "$t/home/.local/opt/nvim-0.12.6/share/nvim/runtime" ]'
expect "says why: names the old version" 'grep -q "0.9.5" "$t/out"'
fake_nvim none
run_install ubuntu good; rc=$?
expect "no nvim at all: the release is installed, apt is not asked" '[ $rc = 0 ] && installed && ! grep -q "^priv" "$log"'
fake_nvim 0.11.2
run_install ubuntu good; rc=$?
expect "0.11.2 already: nothing downloaded or linked" '[ $rc = 0 ] && ! grep -q "^curl" "$log" && [ ! -e "$t/home/.local/bin/nvim" ]'
fake_nvim 0.9.5
run_install ubuntu bad; rc=$?
expect "sha256 mismatch: fails, nothing installed" '[ $rc != 0 ] && [ ! -e "$t/home/.local/bin/nvim" ] && [ ! -e "$t/home/.local/opt/nvim-0.12.6" ] && grep -q "sha256 mismatch" "$t/out"'
printf '# no pins\n' >"$t/checksums.none"
run_install ubuntu none; rc=$?
expect "no pin for the URL: fails before downloading" '[ $rc != 0 ] && ! grep -q "^curl" "$log" && grep -q "No pinned sha256" "$t/out"'

echo "# nvim.sh: Arch"
fake_nvim none
run_install arch good; rc=$?
expect "missing: pacman installs neovim, nothing downloaded" '[ $rc = 0 ] && grep -q "priv pacman -S --noconfirm --needed neovim" "$log" && ! grep -q "^curl" "$log"'
fake_nvim 0.12.6
run_install arch good; rc=$?
expect "present: nothing to do" '[ $rc = 0 ] && [ ! -s "$log" ]'

echo "# 05_nvim.sh: the doctor"
# doctor <version> [startup stderr]: 05_nvim.sh against a fake nvim; its output goes to $t/out.
doctor() {
  mkdir -p "$t/dbin"
  printf '#!/bin/sh\ncase "$1" in --version) echo "NVIM v%s" ;; esac\n[ -n "${FAKE_STARTUP:-}" ] && printf "%%s\\n" "$FAKE_STARTUP" >&2\nexit 0\n' "$1" >"$t/dbin/nvim"
  chmod +x "$t/dbin/nvim"
  FAKE_STARTUP="${2:-}" PATH="$t/dbin:$BASE" bash "$TESTS/05_nvim.sh" >"$t/out" 2>&1
}
doctor 0.12.6; rc=$?
expect "0.12.6, clean startup: passes" '[ $rc = 0 ]'
doctor 0.9.5; rc=$?
expect "0.9.5: fails and names the version and the minimum" '[ $rc != 0 ] && grep -q "0.9.5" "$t/out" && grep -q "0.11" "$t/out"'
doctor 0.12.6 "Error detected while processing command line:
E5113: Error while calling lua chunk: telescope.lua:2: Telescope.nvim requires at least nvim-0.11."; rc=$?
expect "a plugin error at startup: fails and shows it" '[ $rc != 0 ] && grep -q "Telescope.nvim requires" "$t/out"'

echo "unit_nvim: $pass ok, $fails failed"
[ "$fails" -eq 0 ]
