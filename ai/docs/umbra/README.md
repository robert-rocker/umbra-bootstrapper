<p align="center">
  <img src="assets/eclipse.svg" alt="Umbra" width="80" height="80">
</p>

# What umbra does for your AI tools

`umbra ai` sets up one set of coding rules for Claude Code, GitHub Copilot and Antigravity, and keeps work and personal setups apart. `um` is the same binary as `umbra`, under a shorter name: `um ai status` and `umbra ai status` are the same command (ADR 0058). Notes, tasks and habits are not part of it: since the refocus of 2026-11-30 they live in AnyType (the refocus plan).

## A short tour

```sh
umbra help            # every command, the environment engine's included
umbra ai help         # the AI-Standard tool's commands
umbra mode            # this environment's Mode: personal or work
umbra doctor          # the environment, python and uv, and the Agent CLIs on PATH
```

## What each page covers

| Page | What it removes |
|---|---|
| [Personal and work](modes.md) | personal accounts and MCP servers on a work machine |
| [Working in the terminal](terminal.md) | remembering flags |
| [How these pages are written](style.md) | — |

## Install

The installer of the public mirror, `umbra-bootstrapper`, installs the `umbra` binary to `~/.local/bin`, links `um` to it when that name is free or already Umbra's, and unpacks this AI directory to `~/.local/share/umbra/ai`. `umbra ai` runs `python3 -I <ai dir>/tools/umbra_ai.py`; it finds the AI directory through `UM_AI_DIR`, the clone the binary was built in, or that install:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
export UM_AI_DIR=~/src/umbra/ai    # only to use a clone's AI directory instead
```

## AI tools

`umbra ai` sets up the AI-Standard for Claude Code, Copilot and Antigravity: rules, profiles and routing. The rules, and how to change them, are in [the AI-Standard's README](../../standard/README.md).
