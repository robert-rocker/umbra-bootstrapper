# Changelog

Notable changes to the Umbra bootstrapper. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are this repository's tags. Each [release](https://github.com/robert-rocker/umbra-bootstrapper/releases) also lists its commits.

## [Unreleased]

### Fixed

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
