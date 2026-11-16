#!/usr/bin/env bash
# install.sh — the single Umbra command (ADR 0014, 0016–0018).
#
#   curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
#
# Detects the platform (WSL Ubuntu/Arch, native Ubuntu/Arch, Omarchy) and, in a terminal, opens
# umbra-setup, the TUI (pinned and verified, ADR 0038); the selection goes to env/wsl/bootstrap.sh.
# Flags (no TUI, no download): --yes, --profile personal|work, --components a,b,
# --skip c. UM_SELECT=<item ids> selects items without a menu. --dry-run prints the platform and
# the selection and changes nothing. Other flags (--user, --shell, --theme, …) go to bootstrap.sh.
set -euo pipefail

UM_BOOTSTRAPPER_REPO="${UM_BOOTSTRAPPER_REPO:-https://github.com/robert-rocker/umbra-bootstrapper.git}"
UM_BRANCH="${UM_BRANCH:-main}"
UM_THEME_REPO="${UM_THEME_REPO:-https://github.com/robert-rocker/omarchy-umbra-theme.git}"

# run_priv: copy of the helper in env/wsl/install/common.sh (ADR 0021); nothing else is here yet.
run_priv() {
  if [ "$(id -u)" -eq 0 ]; then "$@"; return; fi
  if command -v sudo >/dev/null 2>&1; then
    if sudo -n true 2>/dev/null; then sudo -n "$@"; return; fi
    if [ -t 0 ] || [ -t 2 ]; then sudo "$@"; return; fi
  fi
  echo "[ERROR] need root for: $*; no usable sudo for user $(id -un)." >&2
  return 77
}

# A fresh Arch has no git, no sudo and, when imported, no keyring. As root, get git with a full
# upgrade; on Omarchy (ADR 0011) only pacman -S.
install_git_pacman() {
  if [ "$(id -u)" -eq 0 ] && grep -q '^ID=arch' /etc/os-release 2>/dev/null; then
    if ! keys="$(pacman-key --list-keys 2>/dev/null)" || [ -z "$keys" ]; then
      pacman-key --init
      pacman-key --populate archlinux
    fi
    pacman -Syu --noconfirm --needed git
  else
    run_priv pacman -S --noconfirm --needed git
  fi
}

SOURCE_PATH="${BASH_SOURCE[0]:-}"
SCRIPT_DIR=""
[ -n "$SOURCE_PATH" ] && [ -f "$SOURCE_PATH" ] && SCRIPT_DIR="$(cd -- "$(dirname "$SOURCE_PATH")" && pwd)"

# ---------------------------------------------------------------------------
# Piped from curl: fetch the bootstrapper, then run its install.sh.
# ---------------------------------------------------------------------------
if [ -z "$SCRIPT_DIR" ] || [ ! -f "$SCRIPT_DIR/env/wsl/bootstrap.sh" ]; then
  dest="${UM_BOOTSTRAPPER_DIR:-$HOME/.local/share/umbra/bootstrapper}"
  echo "[INFO] Fetching the Umbra bootstrapper into $dest (branch: $UM_BRANCH)..." >&2
  if ! command -v git >/dev/null 2>&1; then
    if command -v apt-get >/dev/null 2>&1; then
      run_priv apt-get update && run_priv apt-get install -y git
    elif command -v pacman >/dev/null 2>&1; then
      install_git_pacman
    else
      echo "[ERROR] git is missing and no supported package manager was found." >&2
      exit 1
    fi
  fi
  if [ -d "$dest/.git" ]; then
    git -C "$dest" pull -q --ff-only || echo "[WARN] Could not update $dest; using it as it is." >&2
  else
    mkdir -p "$(dirname "$dest")"
    git clone -q --depth=1 --branch "$UM_BRANCH" "$UM_BOOTSTRAPPER_REPO" "$dest"
  fi
  if [ ! -t 0 ] && [ -r /dev/tty ] && { : </dev/tty; } 2>/dev/null; then
    exec bash "$dest/install.sh" "$@" </dev/tty
  fi
  exec bash "$dest/install.sh" "$@"
fi

# common.sh sets its own SCRIPT_DIR; keep the bootstrapper root separately.
BOOT_ROOT="$SCRIPT_DIR"
export UM_ENV_DIR="$BOOT_ROOT/env/wsl"
# common.sh defaults UM_MODE to personal; keep what the caller actually set.
profile_env="${UM_MODE:-}"
# shellcheck source=env/wsl/install/common.sh
source "$UM_ENV_DIR/install/common.sh"
# shellcheck source=env/wsl/install/selector.sh
source "$UM_ENV_DIR/install/selector.sh"

# ---------------------------------------------------------------------------
# Flags
# ---------------------------------------------------------------------------
explicit=0 yes=0 dry_run=0 profile="$profile_env" comps="" skip="${UM_SKIP:-}"
pass=()
while [ $# -gt 0 ]; do
  case "$1" in
    --yes|--noninteractive) yes=1 explicit=1; shift ;;
    --profile)
      case "${2:-}" in
        personal|work) profile="$2" ;;
        *) die "--profile must be personal or work" ;;
      esac
      explicit=1; shift 2 ;;
    --components) comps="${2:?--components needs a list}"; explicit=1; shift 2 ;;
    --skip) skip="${2:?--skip needs a list}"; explicit=1; shift 2 ;;
    --dry-run) dry_run=1; shift ;;
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
    *) pass+=("$1"); shift ;;
  esac
done
[ -z "${UM_SELECT:-}" ] || explicit=1
[ "${UM_NONINTERACTIVE:-0}" != 1 ] || yes=1

interactive=0
if [ "$explicit" = 0 ] && [ "$yes" = 0 ] && [ -t 1 ] && { : </dev/tty; } 2>/dev/null; then
  interactive=1
fi

UM_SETUP_DIR="$(mktemp -d)"
export UM_SETUP_DIR
trap 'rm -rf "$UM_SETUP_DIR"' EXIT

platform="$(um_platform)" || die "Unsupported system. Umbra supports Ubuntu and Arch (WSL or native) and Omarchy."
log_info "Platform: $platform"

# umbra-setup, the TUI (ADR 0037, 0038): pinned, sha256-checked, signature and attestation checked
# when cosign or gh are here. It asks everything, then runs this script again with explicit flags.
# Not available (no pinned release, download failed) or a failed check: stop and name the flags.
if [ "$interactive" = 1 ] && [ "$dry_run" = 0 ]; then
  rc=0
  setup_bin="$(fetch_setup)" || rc=$?
  if [ "$rc" = 2 ]; then
    die "umbra-setup failed a check (see above). Run again with --yes --components … to install without it."
  fi
  if [ "$rc" != 0 ]; then
    die "umbra-setup is not available (see above). Run again with --yes (and --profile, --components) to install without it."
  fi
  setup_bin="$(install_setup_bin "$setup_bin")"
  rc=0
  "$setup_bin" --env-dir "$UM_ENV_DIR" </dev/tty || rc=$?
  exit "$rc"
fi

# Without the TUI (flags, no terminal, --dry-run): profile from the flag or UM_MODE; otherwise the
# one stored on this machine, so a work machine stays work; otherwise personal.
profile="$(resolve_profile "$profile")"
export UM_PROFILE_RESOLVED=1

# ---------------------------------------------------------------------------
# Selection → --components
# ---------------------------------------------------------------------------
access=0
if umbra_ai_access; then access=1; fi

if [ -z "$comps" ]; then
  if [ -n "${UM_SELECT:-}" ]; then
    ids="$UM_SELECT"
  else
    ids="$(selector_defaults "$platform" "$access")"
  fi
  if [[ ",$ids," == *",umbra-ai,"* ]] && [ "$access" = 0 ]; then
    log_warn "$UM_AI_PRIVATE_MSG"
    ids="$(echo ",$ids," | sed 's/,umbra-ai,/,/; s/^,//; s/,$//')"
  fi
  [ -n "$ids" ] || die "Nothing selected."
  comps="$(items_to_components "$platform" "$ids")"
  [ -n "$comps" ] || die "Nothing selected that $platform offers."
elif [ "$access" = 0 ] && [[ ",$comps," =~ ,(um|vault|ai-standard), ]]; then
  log_warn "$UM_AI_PRIVATE_MSG"
fi

if [ "$dry_run" = 1 ]; then
  echo "platform=$platform profile=$profile components=$comps skip=$skip ai_access=$access"
  exit 0
fi

# Umbra AI selected and not here yet: clone it with the user's own credentials (ADR 0018).
# As root this waits for stage 2, so the clone lands in the new user's home.
if [ "$access" = 1 ] && [ "$(id -u)" -ne 0 ] && [[ ",$comps," =~ ,(um|vault), ]] && ! find_umbra_core >/dev/null 2>&1; then
  log_info "Cloning the Umbra core into $UM_CORE_CLONE_DIR"
  clone_umbra_core
fi
if [ "$access" = 1 ] && [ "$(id -u)" -ne 0 ] && [[ ",$comps," =~ ,(um|vault|ai-standard), ]] && ! find_umbra_ai >/dev/null 2>&1; then
  log_info "Cloning umbra-ai into $UM_AI_CLONE_DIR"
  clone_umbra_ai
fi

# ---------------------------------------------------------------------------
# Omarchy: the theme comes from its repo (ADR 0012, 0014; O3), the rest from bootstrap.sh.
# ---------------------------------------------------------------------------
omarchy_theme() {
  local dir="$HOME/.config/omarchy/themes/umbra" src="$BOOT_ROOT/themes/omarchy/umbra"
  if command -v omarchy >/dev/null 2>&1 \
    && GIT_TERMINAL_PROMPT=0 timeout 15 git ls-remote -q "$UM_THEME_REPO" HEAD >/dev/null 2>&1; then
    log_info "Installing the Umbra theme: omarchy theme install $UM_THEME_REPO"
    # `omarchy theme install` clones into ~/.config/omarchy/themes/umbra and applies it
    # (observed on Omarchy 4, read-only, 2026-10-29).
    omarchy theme install "$UM_THEME_REPO"
    return 0
  fi
  log_warn "Theme repo not reachable; installing the bundled copy into $dir."
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$dir"
    cp -f "$src/colors.toml" "$src/icons.theme" "$dir/"
  fi
  if command -v omarchy >/dev/null 2>&1; then
    omarchy theme set umbra
  fi
}

args=(--profile "$profile" --components "$comps")
[ -z "$skip" ] || args+=(--skip "$skip")
[ "$yes" = 0 ] || args+=(--yes)
# After the menu, bootstrap.sh does not ask about Kubernetes again. Without the menu the
# chezmoi data stays exactly what the equivalent bootstrap.sh flags give (Gate 3).
if [ "$interactive" = 1 ] && [ -z "${UM_ENABLE_K8S:-}" ]; then
  if [[ ",$comps," == *",k8s,"* ]]; then export UM_ENABLE_K8S=1; else export UM_ENABLE_K8S=0; fi
fi

if [ "$platform" = omarchy ]; then
  export UM_OS=omarchy
  omarchy_theme
fi

log_info "Profile: $profile · components: $comps${skip:+ · skip: $skip}"
exec bash "$UM_ENV_DIR/bootstrap.sh" "${args[@]}" "${pass[@]}"
