<p align="center">
  <img src="assets/eclipse.svg" alt="Umbra" width="80" height="80">
</p>

# What umbra does for your AI tools

`umbra ai` sets up one set of coding rules for Claude Code, GitHub Copilot and Antigravity, and keeps work and personal setups apart. `um` is the same binary as `umbra`, under a shorter name: `um ai status` and `umbra ai status` are the same command (ADR 0058). Notes, tasks and habits are not part of it: since the refocus of 2026-11-30 they live in AnyType ([refocus plan](../plans/refocus.md)).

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

`install.sh` at the root of `umbra` installs the `umbra` binary to `~/.local/bin` and links `um` to it, when that name is free or already Umbra's. `umbra ai` runs `python3 -I <ai dir>/tools/umbra_ai.py`; it finds the AI directory through `UM_AI_DIR`, or in the clone the binary was built in:

```sh
git clone <umbra> ~/.local/share/umbra/umbra      # private repository; the public mirror comes with M5
export UM_AI_DIR=~/.local/share/umbra/umbra/ai    # not needed for a binary built inside the clone
```

## AI tools

`umbra ai` sets up the AI-Standard for Claude Code, Copilot and Antigravity: rules, profiles and routing. It has its own page: the [AI README](../../README.md).
