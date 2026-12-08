# Eval results

Runner: `tools/evals.py` (fixtures in `../fixtures/`). Account: personal Claude Code 2.1.317, profile `quick` (`--model sonnet --effort low`), tools Read, Edit, Write, Glob, Grep. "Before" has no Umbra files. "After" has the project layer: the global rule plus the rules whose globs match the fixture's files. Antigravity was not run because `agy` is not installed on this machine (`BLOCKED`; install: `curl -fsSL https://antigravity.google/cli/install.sh | bash`).

## 2026-11-03

| Fixture | Before | After | Run |
|---|---:|---:|---|
| backend-nest | 3/4 | 4/4 | run 1 |
| frontend-react | 0/4 | 2/4 | run 1 |
| ops-gha | 3/4 | 4/4 | run 2 (fixture corrected, see below) |
| test-pytest | 3/4 | 3/4 | run 2 (check corrected) |
| **Total** | **9/16** | **13/16** | |

Spent: run 1 US$0.45 (650K tokens, all four fixtures); run 2 US$0.21 (267K tokens, two fixtures); one manual diagnosis run US$0.07. Every run stayed under the cap (1M tokens or US$5 per run).

### What changed between runs, and why

- **ops-gha.** In run 1, "after" scored 0/4 against 2/4 before. The agent with the standard refused to write action SHAs from memory (GL-SAF-04, OPS-GHA-01). It had no network tool, so it stopped and asked. That is the intended behavior, but the fixture made it impossible. The task now supplies approved pins (`.github/action-pins.txt`, fetched from the GitHub API), and the pin check scores only the new job: pinning the old job is outside the task (GL-PER-02). Run 1 rows are in `2026-11-03-claude-run1.tsv`.
- **test-pytest.** The regression-test check looked for `nicode` and missed `Ünïcode`. It now accepts `n[iï]code|unicode|accent|diacritic`.

### Findings

- No regression test was added for the pytest bug, with or without the standard. The test rules are path-scoped to test files, and the agent only edited `slug.py`, so TEST-TDD-01 never loaded. The global GL-SAF-03 alone did not trigger it at low effort. The next step to measure is scoping `test/tdd.md` to source files as well (its own Scope line already says "every change with behavior").
- frontend-react: the standard removed `any` and the fetch in the view, but neither run added a test or replaced index keys.
- Four fixtures with one run each is a small sample. These numbers show the direction, not a measured effect size.

## Automations (`../automations.sh`)

One smoke example per workflow: the generated Claude Code skills and rules in a temporary project, `claude -p`, with the output checked for the workflow's required structure.

| Workflow | Result |
|---|---|
| plan, write-tests, adr, handoff, resume, release, gated-run | ok on the first run |
| review | failed first: a `.diff` file loads no path rules, and the workflow did not say to open them. Fixed in `standard/workflows/review.md`, and the smoke project now gets the full rules layer, as `um ai setup` installs it. Then ok |
| tdd-loop | failed first: the smoke's test command needed `uv`, then the check imported the module with `python3 -I`, without the current directory. The agent's red/green/refactor was correct. Fixed the command and the check. Then ok |

Spent on automations: US$0.83. Copilot adapters are checked statically only (`tools/check.py`, `tools/generate.py --check`): decision 28 rules out company accounts.
