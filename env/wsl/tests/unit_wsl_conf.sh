#!/usr/bin/env bash
# unit_wsl_conf.sh — one restart (ADR 0021, 0024): stage 1's P3 writes all of Umbra's /etc/wsl.conf
# before its restart, so stage 2's wsl.sh finds nothing to change and asks for no second restart.
# Before, stage 1 wrote only systemd and the default user, and the automount options waited for a
# restart nobody asked for. The file is UM_WSL_CONF in a temp dir; any write elsewhere is refused.
# shellcheck disable=SC1090,SC1091,SC2016,SC2030,SC2031,SC2034,SC2317,SC2329 # the fakes are called by the sourced scripts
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
conf="$t/etc/wsl.conf"

# run_priv: writes only inside $t (install's -o/-g dropped: no root here); anything else refused.
fake_priv='run_priv() {
  local last="${*: -1}"
  case "$last" in
    "$t"/*) ;;
    *) echo "refused: $*" >>"$t/refused"; return 1 ;;
  esac
  if [ "$1" = install ]; then cp "${@: -2:1}" "$last"; else "$@"; fi
}'

# stage1 <fs>: stage 1's P3 on $conf. stage2 <fs>: stage 2's configure_wsl_conf on the result;
# prints UM_WSL_CONF_CHANGED.
stage1() (
  export UM_WSL_CONF="$conf" UM_USERNAME=rocker
  source "$ENV_DIR/install/stage1.sh"
  eval "$fake_priv"
  UM_DET_WINDOWS_FS="$1"
  p3_apply && p3_post
) >"$t/out1" 2>&1
stage2() (
  export UM_WSL_CONF="$conf"
  source "$ENV_DIR/install/wsl.sh"
  eval "$fake_priv"
  UM_DET_WINDOWS_FS="$1"
  configure_wsl_conf >/dev/null 2>&1
  echo "$UM_WSL_CONF_CHANGED"
)
fresh() { rm -rf "${t:?}/etc" "${t:?}/refused"; mkdir -p "$t/etc"; [ "$1" = none ] || printf '%s\n' "$1" >"$conf"; }

for start in none "[boot]
systemd=true"; do
  label="no wsl.conf (Arch)"; [ "$start" = none ] || label="Ubuntu's [boot] systemd=true"
  echo "# $label, Windows files on 9p"
  fresh "$start"
  stage1 9p; rc=$?
  expect "stage 1 writes the temp file only, P3 passes" '[ $rc = 0 ] && [ -s "$conf" ] && [ ! -e "$t/refused" ]'
  expect "stage 1 sets systemd and the default user" 'grep -qx "systemd=true" "$conf" && grep -qx "default=rocker" "$conf"'
  expect "stage 1 also sets the automount options, interop and network" 'grep -qx "options=\"metadata,umask=22,fmask=11\"" "$conf" && grep -qx "appendWindowsPath=true" "$conf" && grep -qx "generateResolvConf=true" "$conf"'
  expect "stage 2 then changes nothing: no second restart" 'grep -q "^options=" "$conf" && [ "$(stage2 9p)" = 0 ]'
done

echo "# virtiofs: the drvfs options stay out in both stages"
fresh none
stage1 virtiofs; rc=$?
expect "stage 1 passes without automount options" '[ $rc = 0 ] && ! grep -q "^options=" "$conf" && grep -qx "default=rocker" "$conf"'
expect "stage 2 changes nothing" '[ -s "$conf" ] && [ "$(stage2 virtiofs)" = 0 ]'

echo "# a user's own keys survive both stages (ADR 0024)"
fresh "[interop]
enabled=true
[custom]
key=mine"
stage1 9p
expect "after stage 1" 'grep -qx "\[custom\]" "$conf" && grep -qx "key=mine" "$conf"'
stage2 9p >/dev/null
expect "after stage 2" 'grep -qx "key=mine" "$conf"'

echo "unit_wsl_conf: $pass ok, $fails failed"
[ "$fails" -eq 0 ]
