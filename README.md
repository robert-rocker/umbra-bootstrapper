# Umbra

One command sets up a developer environment the same way on Linux, WSL, Omarchy, macOS and Windows: packages, tools, shell and editor configs, and the Umbra theme. The same binary sets up one set of coding rules for Claude Code, GitHub Copilot and Antigravity, and runs the Orchestrator, which takes JIRA Tickets to a local commit with your approval at each step.

Every environment has one Mode, `personal` or `work`. Work Mode installs only tools that are safe on a company machine, uses only company accounts, and configures no personal AI tool or external MCP server.

## Install

Linux, WSL, Omarchy, macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
```

Windows PowerShell:

```powershell
irm https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.ps1 | iex
```

The installer downloads the latest release of this repository, checks every file against the release's `checksums.txt`, and installs:

- `umbra` to `~/.local/bin`, with `um` as a short link to it when that name is free;
- the AI directory (the AI-Standard and the Orchestrator) to `~/.local/share/umbra/ai` (not on Windows).

It needs no GitHub account. Then:

```sh
umbra plan --mode work         # what would change; nothing is written
umbra apply --mode work        # records the Mode and applies it
umbra doctor                   # the environment, python and uv, and the Agent CLIs on PATH
```

`UMBRA_VERSION=vX.Y.Z` installs a fixed release; `UMBRA_NO_AI=1` installs the binary only.

## Commands

| Command | What it does |
|---|---|
| `umbra plan`, `diff`, `apply`, `uninstall` | preview, compare and apply the environment; uninstall restores backups |
| `umbra mode`, `umbra mode set personal\|work` | show the Mode; change it after seeing what changes |
| `umbra doctor` | check the environment and the AI tools |
| `umbra ai …` | the AI-Standard: `setup`, `init`, `profile`, `route`, `status` ([docs](ai/docs/umbra/README.md)) |
| `umbra orchestrator …` | the Orchestrator: `check`, `scout`, `worker`, `ui`, `units` ([docs](ai/orchestrator/README.md)) |
| `umbra completion zsh\|fish` | shell completion for `umbra` and `um` |

## Verify a release

Each release carries `checksums.txt` and build provenance for every file listed in it:

```sh
gh attestation verify umbra_linux_amd64.tar.gz --repo robert-rocker/umbra-bootstrapper
```

## Where the code comes from

This repository is published from Umbra's private development repository: each publication is one commit with the public part of the tree. Issues are welcome here; pull requests are read, and changes are made in the private repository and published back.

Version 1, the Bash bootstrapper with its `umbra-setup` menu, is at tag `v1.0.0` and its release.

## License

MIT: see [LICENSE](LICENSE).
