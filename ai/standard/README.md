# AI-Standard

The canonical source of every Umbra AI instruction. Edit files here, then run `python3 -I tools/generate.py`. The files under `adapters/` are generated, and `tools/generate.py --check` fails when they drift.

## Layers

| Layer | Files | Loaded |
|---|---|---|
| global | `global/persona.md`, `safety.md`, `work-mode.md` | always |
| repo | a stack note written by `um ai init` | always, in that repo |
| path | `frontend/`, `backend/`, `ops/`, `test/` (globs in `manifest.toml`) | when a matching file is in play |
| workflow | `workflows/*.md` | on demand (skill, prompt file, agent) |

**Precedence:** project > AI-Standard > global persona > user defaults. Safety and work-mode rules can't be overridden. A rule that replaces another says `overrides <ID>`.

## Rule format

```
- **FE-CORE-01** (typing) One checkable rule.
```

The ID is unique. The key in parentheses names the topic:
- **Conflict check:** two files that load for the same path may not share a key unless one rule says `overrides <ID>`.
- **Duplication check:** the same rule text may not appear twice.

Each file has `Scope`, `Sources` (versions with the URL and date they were fetched), `Reject the PR`, then optionally `Patterns`, `Anti-patterns` and `Verify`.

## Budgets

Estimates are characters ÷ 4.

| Class | Budget | Now (`tools/check.py budget`) |
|---|---:|---:|
| Always loaded, per agent | 2,500 | Claude ≈ 1,320 · Copilot ≈ 860 · Antigravity ≈ 1,220 |
| Path-scoped file | 1,200 | largest ≈ 460 |
| On-demand workflow | 3,000 | largest ≈ 370 |

## Where each agent loads files

Fetched 2026-11-03:

| Agent | Mechanism | Source |
|---|---|---|
| Claude Code | `~/.claude/rules/*.md` without `paths:` load always; with `paths:` only for matching files; skills and agents: description always, body on demand | https://code.claude.com/docs/en/memory, https://code.claude.com/docs/en/skills, https://code.claude.com/docs/en/sub-agents |
| GitHub Copilot | `.github/copilot-instructions.md` always; `.github/instructions/*.instructions.md` with `applyTo`; prompt files `.github/prompts/*.prompt.md`; custom agents `*.agent.md` (body ≤ 30,000 chars) | https://docs.github.com/en/copilot/how-tos/configure-custom-instructions/add-repository-instructions, https://code.visualstudio.com/docs/copilot/customization/prompt-files, https://docs.github.com/en/copilot/reference/custom-agents-configuration |
| Antigravity | `.agents/rules/*.md` and `~/.gemini/config/rules/` with `trigger` (`always_on`, `model_decision`, `glob`, `manual`); skills `~/.gemini/config/skills/`; always-on rules share a 20,000-token budget | https://antigravity.google/docs/rules, https://antigravity.google/docs/customization-discovery |

Still `verify`:
- the name of the glob key in Antigravity rule frontmatter (`globs:` is used);
- a user-level Copilot instruction file (none is used);
- the directory for Copilot custom agents (`.github/agents/` is used).
