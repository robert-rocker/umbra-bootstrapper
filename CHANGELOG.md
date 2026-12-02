# Changelog

Notable changes to the Umbra bootstrapper. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are this repository's tags. Each [release](https://github.com/robert-rocker/umbra-bootstrapper/releases) also lists its commits.

## [Unreleased]

### Changed

- SECURITY.md says that the `v1.0.0` tags are unsigned: the cosign signature on the release assets is the signature for 1.0.0, and tags are signed from 1.0.1 on.
- The installer runs umbra-setup 1.0.0 (was 0.6.0), so the scan fix listed under 1.0.0 (the `sudo -n true` without a controlling terminal) now reaches you.

### Fixed

- On Ubuntu 26.04, whose `date` is uutils coreutils, every event in `~/.local/state/um/setup-*.events` had a malformed timestamp, and some were out of order. Timestamps now come from bash's own clock.

## [1.0.0] - 2026-12-01

The first public release: the Windows command (`install.ps1`) and the Linux command (`install.sh`), both in the README.

### Fixed

- A fresh WSL install from the Windows command now finishes. On a Windows Terminal whose `profiles.defaults` set no color scheme or font, the Windows Terminal step stopped the install with no message.
- On Ubuntu 24.04, Neovim showed an error on every start (apt's 0.9.5 is older than the config's plugins need). The installer now installs Neovim 0.12.6 from its pinned, checksum-verified release when the system's is older than 0.11, and the doctor fails on an old Neovim or on errors when it starts.
- A fresh WSL install needs only one restart. Before, part of `/etc/wsl.conf` (the drive mount options) only applied after a second restart that nothing asked for.
- On a machine with passwordless sudo, umbra-setup's scan could lose the terminal's answer about its background (so a light terminal did not always get lux preselected) or a key typed in the first second. The scan's `sudo -n true` now runs without a controlling terminal.
- A machine installed with the work profile stays work when a later run names no profile. Before, `install.sh --yes` or `bootstrap.sh --yes` with no `--profile` installed the personal profile over it. Naming `--profile personal` on a work machine still switches, and now says what changes.
- The doctor's dev-stack check (`env/wsl/tests/07_devstack.sh`) sometimes reported "No default Node version set in fnm" when one was set.

### Added

- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, issue and pull request templates, and this file.
- Fedora is listed under Planned platforms.

### Changed

- `scripts/verify.sh` names the failing Go or PTY test in its result line.

## [0.6.0] - 2026-11-08

- umbra-setup reads the terminal's background at start: a light background preselects the lux variant. `UM_THEME`, a stored choice and your own selection win.
- The `um` menu item installs the Umbra core.

## [0.5.0] - 2026-11-06

- A Shell screen in umbra-setup: zsh, fish or none, and PowerShell 7 on WSL.
- "Make default" after the run: the login shell, and PowerShell 7 as Windows Terminal's default profile, each after you confirm.
- `packages.tsv` lists every package with a description; `--skip-packages` leaves optional ones out.

## [0.4.0] - 2026-11-06

- Windows Terminal: an Umbra profile and schemes as a fragment, without touching your own profiles.
- `install.ps1` runs both stages of a fresh WSL install from PowerShell.
- Fixes to the doctor's Windows path lookup and to removing the PowerShell prompt block.

## [0.3.2] - 2026-11-06

- umbra-setup: fixes to the account screen, the run order, the void background and leaving WSL at the restart point.

## [0.3.1] - 2026-11-06

- umbra-setup replaces the gum menu. Stage 2 of a fresh WSL install runs inside it.

## [0.3.0] - 2026-10-29

- One command for WSL, native Ubuntu and Arch, and Omarchy, with a component menu.
- chezmoi deploys the dotfiles; an install made with 0.2.0 is adopted, and a file of yours at a target is backed up first.
- The Omarchy theme is installed from its own repository with `omarchy theme install`.

## [0.2.0] - 2026-10-28

- First tagged release: the WSL Ubuntu and Arch bootstrap, with `--yes`, `--profile`, `--components` and `--skip`.
