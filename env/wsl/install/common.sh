#!/usr/bin/env bash
set -euo pipefail

SOURCE_PATH="${BASH_SOURCE[0]:-${0:-}}"
if [ -z "$SOURCE_PATH" ]; then
  SOURCE_PATH="$PWD"
fi
SCRIPT_DIR="$(cd -- "$(dirname "$SOURCE_PATH")" && pwd)"
UM_ENV_DIR="${UM_ENV_DIR:-$(cd -- "$SCRIPT_DIR/.." && pwd)}"

UM_NONINTERACTIVE="${UM_NONINTERACTIVE:-0}"
UM_VERBOSE="${UM_VERBOSE:-0}"
UM_SHELL="${UM_SHELL:-}"
UM_THEME="${UM_THEME:-}"
UM_ENABLE_K8S="${UM_ENABLE_K8S:-}"
# Non-interactive mode: profile (same values as um's UM_MODE) and component selection.
UM_MODE="${UM_MODE:-personal}"
UM_COMPONENTS="${UM_COMPONENTS:-}"
UM_SKIP="${UM_SKIP:-}"

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; CYAN='\033[0;36m'; NC='\033[0m'

# Phase event stream (ADR 0040): when UM_EVENTS names a writable file or FIFO, the helpers below
# also append one event per line, "v1<TAB>timestamp<TAB>kind<TAB>phase<TAB>state<TAB>message".
# Without UM_EVENTS nothing else changes. UM_PHASE is the phase set by phase_start.
UM_PHASE="${UM_PHASE:-}"

# um_event <kind> <phase> <state> [message]: append one event; never fails the caller.
um_event() {
  [ -n "${UM_EVENTS:-}" ] || return 0
  local LC_ALL=C msg="${4:-}" ts
  msg="${msg//$'\t'/ }"
  msg="${msg//$'\n'/ }"
  msg="${msg//$'\r'/ }"
  msg="${msg:0:512}"
  # Bash's own clock (5.0+), not date(1): uutils' date (Ubuntu 26.04) ignores the width in %3N and
  # drops leading zeros, so 36.075 came out as 36.75828086 and sorted after 36.188.
  if [[ ${EPOCHREALTIME:-} =~ ^([0-9]+)[.,]([0-9]{3}) ]]; then
    ts="$(export TZ=UTC0; printf '%(%Y-%m-%dT%H:%M:%S)T' "${BASH_REMATCH[1]}").${BASH_REMATCH[2]}Z"
  else
    ts="$(date -u +%Y-%m-%dT%H:%M:%S.%3NZ)"
  fi
  { printf 'v1\t%s\t%s\t%s\t%s\t%s\n' "$ts" "$1" "$2" "$3" "$msg" >>"$UM_EVENTS"; } 2>/dev/null || true
}

log_info() { echo -e "${BLUE}[INFO]${NC} $*" >&2; um_event log "${UM_PHASE:--}" info "$*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*" >&2; um_event log "${UM_PHASE:--}" warn "$*"; }
log_error() { echo -e "${RED}[ERROR]${NC} $*" >&2; um_event log "${UM_PHASE:--}" error "$*"; }
log_step() { echo -e "${CYAN}==>${NC} $*" >&2; um_event log "${UM_PHASE:--}" info "$*"; }

# phase_start <id>: marks the start of a phase for front ends (ADR 0040); prints nothing. When the
# script exits without a gate event, the EXIT trap ends the phase: ok on exit 0, fail otherwise.
# A front end asks to stop between phases by creating the file UM_STOP names: no phase starts after
# it exists (exit 130), and the phase that is running always finishes (ux-spec §3.1).
UM_PHASE_ENDED=0
phase_start() {
  if [ -n "${UM_STOP:-}" ] && [ -e "$UM_STOP" ]; then
    UM_EVENTS='' log_warn "Stopped before $1 (asked by umbra-setup)."
    exit 130
  fi
  UM_PHASE="$1"
  UM_PHASE_ENDED=0
  um_event phase "$1" start
  trap '_um_phase_exit $?' EXIT
}

_um_phase_exit() {
  [ "$UM_PHASE_ENDED" = 1 ] && return 0
  if [ "$1" -eq 0 ]; then
    um_event phase "$UM_PHASE" ok
  else
    um_event phase "$UM_PHASE" fail "exit $1"
  fi
}

# phase_skip: the phase's component is not selected; end the phase as skipped and exit 0.
phase_skip() {
  UM_PHASE_ENDED=1
  um_event phase "${UM_PHASE:--}" skip
  exit 0
}

die() { log_error "$*"; exit 1; }

# Opt-in components (install.sh, ADR 0017, 0018) run only when UM_COMPONENTS names them,
# so a plain `bootstrap.sh --yes` installs what it always did. pwsh7 installs Windows software.
UM_OPTIN_COMPONENTS="desktop um vault ollama pwsh7"

# component_enabled <name>: true unless excluded by UM_COMPONENTS (allow-list) or UM_SKIP.
component_enabled() {
  local name="$1"
  if [ -n "$UM_COMPONENTS" ] && [[ ",$UM_COMPONENTS," != *",$name,"* ]]; then
    return 1
  fi
  if [[ " $UM_OPTIN_COMPONENTS " == *" $name "* ]] && [[ ",$UM_COMPONENTS," != *",$name,"* ]]; then
    return 1
  fi
  [[ ",$UM_SKIP," != *",$name,"* ]]
}

# run_priv <command...>: runs a command as root (ADR 0021): directly when already root, otherwise
# through sudo. Returns 77 with the reason when neither works. The only sudo in the installer,
# apart from its copy in install.sh.
run_priv() {
  if [ "$(id -u)" -eq 0 ]; then "$@"; return; fi
  if command -v sudo >/dev/null 2>&1; then
    if sudo -n true 2>/dev/null; then sudo -n "$@"; return; fi
    # sudo prompts on the terminal, so a terminal on stdin or stderr is enough (pipes into tee).
    if [ -t 0 ] || [ -t 2 ]; then sudo "$@"; return; fi
  fi
  log_error "need root for: $*"
  log_error "no usable sudo for user $(id -un) (installed: $(command -v sudo >/dev/null 2>&1 && echo yes || echo no), groups: $(id -nG))"
  return 77
}

# phase_gate <id> <failure message> <command...>: a side-effect-free postcondition (ADR 0023).
phase_gate() {
  local id="$1" msg="$2"
  shift 2
  if "$@" >/dev/null 2>&1; then
    UM_EVENTS='' log_info "gate $id: ok"
    um_event phase "${UM_PHASE:-$id}" ok "gate $id"
    UM_PHASE_ENDED=1
    return 0
  fi
  UM_EVENTS='' log_error "gate $id failed: $msg"
  um_event phase "${UM_PHASE:-$id}" fail "$msg"
  UM_PHASE_ENDED=1
  return 1
}

# Set key=value inside an INI section, preserving the rest of the file.
# Usage: set_ini_key <file> <section> <key> <value>
set_ini_key() {
  local file="$1" section="$2" key="$3" value="$4"
  if [ ! -f "$file" ]; then
    printf '[%s]\n%s=%s\n' "$section" "$key" "$value" > "$file"
    return 0
  fi
  local tmp
  tmp="$(mktemp)"
  awk -v section="$section" -v key="$key" -v value="$value" '
    BEGIN { in_section = 0; done = 0; seen_section = 0 }
    /^\[.*\]$/ {
      if (in_section && !done) { print key "=" value; done = 1 }
      in_section = (tolower($0) == "[" tolower(section) "]")
      if (in_section) seen_section = 1
      print
      next
    }
    {
      if (in_section && !done) {
        line = $0
        gsub(/[ \t]/, "", line)
        split(line, kv, "=")
        if (tolower(kv[1]) == tolower(key)) { print key "=" value; done = 1; next }
      }
      print
    }
    END {
      if (!seen_section) { print "[" section "]"; print key "=" value }
      else if (!done) { print key "=" value }
    }
  ' "$file" > "$tmp" && cat "$tmp" > "$file" && rm -f "$tmp"
}

# wsl_conf_merge <section> <key> <value> ...: sets keys in /etc/wsl.conf and keeps everything else
# (ADR 0024). Writes, with one backup, only when something changes; UM_WSL_CONF_CHANGED is 1 after
# a write and 0 otherwise. UM_WSL_CONF is the file (tests point it at a temp dir).
UM_WSL_CONF="${UM_WSL_CONF:-/etc/wsl.conf}"
UM_WSL_CONF_CHANGED=0
wsl_conf_merge() {
  local tmp
  tmp="$(mktemp)"
  if [ -f "$UM_WSL_CONF" ]; then
    cp "$UM_WSL_CONF" "$tmp"
  fi
  while [ $# -ge 3 ]; do
    set_ini_key "$tmp" "$1" "$2" "$3"
    shift 3
  done
  UM_WSL_CONF_CHANGED=0
  if ! cmp -s "$tmp" "$UM_WSL_CONF"; then
    if [ -f "$UM_WSL_CONF" ]; then
      run_priv cp "$UM_WSL_CONF" "$UM_WSL_CONF.backup.$(date +%Y%m%d_%H%M%S)" || { rm -f "$tmp"; return 1; }
    fi
    run_priv install -m 0644 -o root -g root "$tmp" "$UM_WSL_CONF" || { rm -f "$tmp"; return 1; }
    UM_WSL_CONF_CHANGED=1
  fi
  rm -f "$tmp"
}

# wsl_conf_merge_umbra [<section> <key> <value> ...]: all of Umbra's wsl.conf, plus the given keys.
# Stage 1 writes it before its restart, so stage 2's wsl.sh finds nothing to change and no second
# restart is needed. The documented automount options are drvfs options; whether virtiofs takes
# them is not documented, so they stay out there (UM_DET_WINDOWS_FS, from wsl_detect).
wsl_conf_merge_umbra() {
  local automount_options=(automount options '"metadata,umask=22,fmask=11"')
  [ "${UM_DET_WINDOWS_FS:-}" != virtiofs ] || automount_options=()
  wsl_conf_merge \
    boot systemd true \
    network generateHosts true \
    network generateResolvConf true \
    interop enabled true \
    interop appendWindowsPath true \
    automount enabled true \
    automount root /mnt/ \
    "${automount_options[@]}" \
    "$@"
}

is_tty() { [ -t 0 ] && [ -t 1 ]; }

# stored_profile: the profile chezmoi stored on this machine (personal or work), or nothing.
# Never fails: callers run under set -e and pipefail, and on a first install there is no file yet.
stored_profile() {
  local file="${XDG_CONFIG_HOME:-$HOME/.config}/chezmoi/chezmoi.toml" line
  [ -r "$file" ] || return 0
  while IFS= read -r line; do
    case "$line" in
      *'profile = "work"'*) echo work; return 0 ;;
      *'profile = "personal"'*) echo personal; return 0 ;;
    esac
  done <"$file"
  return 0
}

# resolve_profile <given>: prints the profile to install with; messages go to stderr.
# A machine installed as work stays work until the profile is named: with no --profile and no
# UM_MODE, the stored profile wins over the default. Naming personal on a work machine is allowed
# and says what changes (docs/philosophy.md, "Personal and work modes").
resolve_profile() {
  local given="${1:-}" stored
  stored="$(stored_profile)"
  if [ -z "$given" ]; then
    if [ "$stored" = work ]; then
      log_info "Keeping the work profile stored on this machine (pass --profile personal to switch)."
    fi
    echo "${stored:-personal}"
    return 0
  fi
  if [ "$given" = personal ] && [ "$stored" = work ]; then
    log_warn "Switching this machine from the work profile to personal: personal AI tools and accounts are allowed from now on, and work mode's limits no longer apply."
  fi
  echo "$given"
}

confirm() {
  local prompt="${1:-Continue?}"
  local default="${2:-y}"
  if [ "$UM_NONINTERACTIVE" = "1" ] || ! is_tty; then
    [ "$default" = "y" ] && return 0 || return 1
  fi
  local suffix
  if [ "$default" = "y" ]; then
    suffix="(Y/n)"
  else
    suffix="(y/N)"
  fi
  read -r -p "$prompt $suffix " reply </dev/tty
  if [ "$default" = "y" ]; then
    [[ "$reply" =~ ^[Nn]$ ]] && return 1 || return 0
  else
    [[ "$reply" =~ ^[Yy]$ ]] && return 0 || return 1
  fi
}

backup_path() {
  local target="$1"
  if [ -e "$target" ] || [ -L "$target" ]; then
    local ts
    ts="$(date +%Y%m%d_%H%M%S)"
    local backup="${target}.backup.${ts}"
    log_warn "Backing up $target -> $backup"
    mv "$target" "$backup"
  fi
}

symlink_with_backup() {
  local src="$1"
  local dest="$2"
  mkdir -p "$(dirname "$dest")"
  if [ -L "$dest" ]; then
    local current
    current="$(readlink "$dest")"
    if [ "$current" = "$src" ]; then
      return 0
    fi
  fi
  if [ -e "$dest" ] || [ -L "$dest" ]; then
    backup_path "$dest"
  fi
  ln -s "$src" "$dest"
}

ensure_cmd() {
  command -v "$1" >/dev/null 2>&1
}

# have_cmds <name...>: all of them exist (`command -v a b` succeeds when any does).
have_cmds() {
  local c
  for c in "$@"; do
    ensure_cmd "$c" || return 1
  done
}

# The package list (install/packages.tsv): one row per package a component installs, for the OSes
# in its os column. UM_SKIP_PACKAGES (--skip-packages) leaves out rows with skip=yes; the others
# are what the component needs and always stay.
UM_SKIP_PACKAGES="${UM_SKIP_PACKAGES:-}"

# pkg_rows <component> [source...]: "name<TAB>pkg<TAB>cmd" of the wanted rows for UM_OS, in file
# order; pkg is the package manager's name. With sources, only rows with one of them.
pkg_rows() {
  local comp="$1"
  shift
  awk -F'\t' -v os="${UM_OS:-}" -v comp="$comp" -v srcs=" $* " -v skip=",$UM_SKIP_PACKAGES," '
    /^#/ || $1 == "name" || $2 != comp { next }
    srcs != "  " && index(srcs, " " $4 " ") == 0 { next }
    $7 == "yes" && index(skip, "," $1 ",") > 0 { next }
    { ok = 0
      if ($3 == "all") ok = 1
      else if (substr($3, 1, 1) == "!") ok = (substr($3, 2) != os)
      else { n = split($3, l, ","); for (i = 1; i <= n; i++) if (l[i] == os) ok = 1 } }
    ok { print $1 "\t" ($5 == "-" ? $1 : $5) "\t" $6 }' "$UM_ENV_DIR/install/packages.tsv"
}

# pkg_list <component> <source...>: the package manager names of those rows, one per line.
pkg_list() { pkg_rows "$@" | cut -f2; }

# pkg_wanted <component> <name>: the row is on this OS and not skipped.
pkg_wanted() { pkg_rows "$1" | cut -f1 | grep -qx -- "$2"; }

run() {
  if [ "$UM_VERBOSE" = "1" ]; then
    log_step "$*"
  fi
  "$@"
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "amd64" ;;
  esac
}

# pin-downloads (ADR 0006): sha256 of a pinned URL, from install/checksums.sha256; empty if absent.
# UM_CHECKSUMS replaces the file for tests (whoever sets the environment already runs the code).
pinned_sha256() {
  awk -v url="$1" '$2 == url { print $1; exit }' "${UM_CHECKSUMS:-$UM_ENV_DIR/install/checksums.sha256}" 2>/dev/null
}

# verify_sha256 <file> <expected>: true only when the file's sha256 is the expected one.
verify_sha256() {
  [ -n "$2" ] && [ "$(sha256sum "$1" | cut -d' ' -f1)" = "$2" ]
}

# Install a single binary from a GitHub release asset into ~/.local/bin.
# Handles .tar.gz/.tgz, .zip and raw binary assets. The download is checked against the
# expected sha256 before it is unpacked; a missing or wrong hash refuses the install.
# Usage: install_release_bin <binary-name> <asset-url> <sha256>
install_release_bin() {
  local name="$1" url="$2" sha="${3:-}" tmp bin
  if ensure_cmd "$name"; then
    return 0
  fi
  if [ -z "$sha" ]; then
    log_warn "No pinned sha256 for $url; refusing to install $name."
    return 1
  fi
  log_info "Installing $name from $url"
  tmp="$(mktemp -d)"
  curl -fsSL -o "$tmp/asset" "$url" || { rm -rf "$tmp"; log_warn "Download failed for $name"; return 1; }
  if ! verify_sha256 "$tmp/asset" "$sha"; then
    rm -rf "$tmp"
    log_warn "sha256 mismatch for $url; refusing to install $name."
    return 1
  fi
  case "$url" in
    *.tar.gz|*.tgz)
      tar -xz -C "$tmp" -f "$tmp/asset" || { rm -rf "$tmp"; log_warn "Unpacking failed for $name"; return 1; }
      rm -f "$tmp/asset"
      ;;
    *.zip)
      unzip -q "$tmp/asset" -d "$tmp" || { rm -rf "$tmp"; log_warn "Unpacking failed for $name"; return 1; }
      rm -f "$tmp/asset"
      ;;
    *)
      mv "$tmp/asset" "$tmp/$name"
      ;;
  esac
  # Release tarballs frequently ship a shell-completion file named after the
  # binary (fastfetch's does: usr/share/bash-completion/completions/fastfetch),
  # and find's traversal order is not guaranteed — so prefer an executable
  # under a bin/ directory, then any executable, before falling back to
  # whatever matches by name (raw single-file downloads arrive mode 0644).
  bin="$(find "$tmp" -type f \( -name "$name" -o -name "$name-*" \) -path '*/bin/*' -perm -u+x 2>/dev/null | head -1)"
  [ -n "$bin" ] || bin="$(find "$tmp" -type f \( -name "$name" -o -name "$name-*" \) -perm -u+x 2>/dev/null | head -1)"
  [ -n "$bin" ] || bin="$(find "$tmp" -type f \( -name "$name" -o -name "$name-*" \) 2>/dev/null | head -1)"
  if [ -z "$bin" ]; then
    rm -rf "$tmp"
    log_warn "No $name binary found in release asset."
    return 1
  fi
  mkdir -p "$HOME/.local/bin"
  install -m 0755 "$bin" "$HOME/.local/bin/$name"
  rm -rf "$tmp"
  log_info "$name installed to ~/.local/bin/$name"
}

select_shell() {
  if [ -n "$UM_SHELL" ]; then
    return 0
  fi
  if [ "$UM_NONINTERACTIVE" = "1" ] || ! is_tty; then
    UM_SHELL="zsh"
    return 0
  fi
  log_info "Choose a shell:"
  echo "1) fish"
  echo "2) zsh"
  read -r -p "Select [1-2] (default 2): " choice </dev/tty
  case "$choice" in
    1) UM_SHELL="fish" ;;
    2|"") UM_SHELL="zsh" ;;
    *) UM_SHELL="zsh" ;;
  esac
}

select_theme() {
  if [ -n "$UM_THEME" ]; then
    return 0
  fi
  # Variants of the one Umbra theme (ADR 0013, 0025); umbra is the default.
  if [ "$UM_NONINTERACTIVE" = "1" ] || ! is_tty; then
    UM_THEME="umbra"
    return 0
  fi
  log_info "Choose the Umbra variant:"
  echo "1) umbra  (dark, default)"
  echo "2) void   (darkest background)"
  echo "3) lux    (light)"
  read -r -p "Select [1-3] (default 1): " choice </dev/tty
  case "$choice" in
    2) UM_THEME="void" ;;
    3) UM_THEME="lux" ;;
    *) UM_THEME="umbra" ;;
  esac
}

export UM_ENV_DIR UM_NONINTERACTIVE UM_VERBOSE UM_SHELL UM_THEME UM_ENABLE_K8S UM_MODE UM_COMPONENTS UM_SKIP UM_SKIP_PACKAGES

UM_AI_REPO_HTTPS="${UM_AI_REPO_HTTPS:-https://github.com/robert-rocker/umbra-ai.git}"
UM_AI_REPO_SSH="${UM_AI_REPO_SSH:-git@github.com:robert-rocker/umbra-ai.git}"

# The Umbra core (`umbra`, alias `um`) lives in the private monorepo since C1 (ADR 0045, 0048);
# umbra-ai (the Standard, `um ai`'s tool) is its ai/ project, also mirrored on its own.
UM_CORE_REPO_HTTPS="${UM_CORE_REPO_HTTPS:-https://github.com/robert-rocker/umbra.git}"
UM_CORE_REPO_SSH="${UM_CORE_REPO_SSH:-git@github.com:robert-rocker/umbra.git}"
UM_CORE_CLONE_DIR="${UM_CORE_CLONE_DIR:-$HOME/.local/share/umbra/umbra}"

# find_umbra_core: prints the monorepo checkout that holds the core: UM_CORE_DIR, then the
# monorepo around this bootstrapper, then the clone made by the um item (UM_CORE_CLONE_DIR).
find_umbra_core() {
  local base d
  base="$(cd -- "$UM_ENV_DIR/../.." && pwd)"
  for d in ${UM_CORE_DIR:+"$UM_CORE_DIR"} "$base/.." "$UM_CORE_CLONE_DIR"; do
    if [ -f "$d/scripts/install-umbra.sh" ] && [ -d "$d/cmd/umbra" ]; then
      (cd -- "$d" && pwd)
      return 0
    fi
  done
  return 1
}

# clone_umbra_core: clones the monorepo with the user's own credentials (ADR 0018). Never starts
# a login.
clone_umbra_core() {
  mkdir -p "$(dirname "$UM_CORE_CLONE_DIR")"
  GIT_TERMINAL_PROMPT=0 git clone -q --depth=1 "$UM_CORE_REPO_HTTPS" "$UM_CORE_CLONE_DIR" 2>/dev/null \
    || GIT_SSH_COMMAND="ssh -o BatchMode=yes" git clone -q --depth=1 "$UM_CORE_REPO_SSH" "$UM_CORE_CLONE_DIR" 2>/dev/null \
    || log_warn "Could not clone the Umbra core (private); um will be skipped."
}

# find_umbra_ai: prints the umbra-ai checkout (ADR 0018): UM_AI_DIR, then the monorepo's ai/
# next to the bootstrapper, then the core clone's ai/, then the clone made by the Umbra AI item
# (UM_AI_CLONE_DIR). Returns 1 when none exists.
UM_AI_CLONE_DIR="${UM_AI_CLONE_DIR:-$HOME/.local/share/umbra/umbra-ai}"
find_umbra_ai() {
  local base d
  base="$(cd -- "$UM_ENV_DIR/../.." && pwd)"
  for d in ${UM_AI_DIR:+"$UM_AI_DIR"} "$base/../ai" "$UM_CORE_CLONE_DIR/ai" "$UM_AI_CLONE_DIR"; do
    if [ -f "$d/tools/umbra_ai.py" ] && [ -d "$d/standard" ]; then
      (cd -- "$d" && pwd)
      return 0
    fi
  done
  return 1
}

# clone_umbra_ai: clones umbra-ai with the user's own credentials (ADR 0018). Runs in the user's
# session, so the clone lands in the user's home. Never starts a login.
clone_umbra_ai() {
  mkdir -p "$(dirname "$UM_AI_CLONE_DIR")"
  GIT_TERMINAL_PROMPT=0 git clone -q --depth=1 "$UM_AI_REPO_HTTPS" "$UM_AI_CLONE_DIR" 2>/dev/null \
    || GIT_SSH_COMMAND="ssh -o BatchMode=yes" git clone -q --depth=1 "$UM_AI_REPO_SSH" "$UM_AI_CLONE_DIR" 2>/dev/null \
    || log_warn "Could not clone umbra-ai; its components will be skipped."
}

# find_ai_standard: prints the umbra-ai checkout that holds the AI-Standard (standard/, adapters/,
# tools/umbra_ai.py; ADR 0028 in the umbrella), or returns 1.
find_ai_standard() {
  local d
  d="$(find_umbra_ai)" || return 1
  [ -f "$d/tools/umbra_ai.py" ] || return 1
  echo "$d"
}
