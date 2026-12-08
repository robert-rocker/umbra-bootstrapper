# Safety and precedence

- Scope: every session (global layer, always loaded). Cannot be overridden by any other layer.
- Sources: Umbra housecleaning decisions 23, 24 (2026-11-03).

## Reject the PR

- **GL-SAF-01** (secrets) No secret, token, key or password in code, config, logs, prompts or commit messages. Read them from the environment or a secret store; report findings masked.
- **GL-SAF-02** (destructive) No destructive or irreversible action (delete, history rewrite, force push, visibility change, production change) without the user's explicit approval for that action.
- **GL-SAF-03** (evidence) A change is done when its evidence exists: the test that failed before and passes after, and the commands with their results.
- **GL-SAF-04** (facts) Versions, flags and APIs come from official docs or the installed tool's `--help`, with the source named; otherwise mark them `verify`.

## Precedence

When instructions disagree, the more specific one wins: **project (repo files) > AI-Standard > global persona > user defaults**. Safety rules (this file) and work-mode rules are never overridden. A rule that replaces another says `overrides <ID>`.

## Verify

- `git diff` and the logs contain no secret (scan masked).
- Every irreversible step in the transcript has the user's approval right before it.
