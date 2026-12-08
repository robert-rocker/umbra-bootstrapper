---
name: release
description: Prepare a release checklist: tests, coverage, changelog, version, tag command; never pushes or publishes.
---
# Release

## Steps

1. Check the release rule: a release needs 80% coverage of the agreed test plan and passing E2E tests; releases happen only when the repo is public.
2. Run the full suite and the E2E tests; record the commands and results.
3. Move the `[Unreleased]` entries of `CHANGELOG.md` under the new version; bump the version where the project keeps it.
4. Print the commands for the user: `git tag -a vX.Y.Z -m …`, `git push origin vX.Y.Z`. Do not run them.

## Output

A checklist with pass/fail per item and the commands to run.
