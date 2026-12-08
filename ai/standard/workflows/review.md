---
name: review
description: Review a diff or PR against the AI-Standard's reject-the-PR rules; report findings with rule IDs, most severe first.
---
# Review a PR or diff

## Inputs

A diff (`git diff <base>...HEAD`), a PR number, or file paths.

## Steps

1. Get the diff and the files it touches. List the Umbra rule files whose globs match those paths, and read them: Claude Code `~/.claude/rules/umbra-*.md` (or `.claude/rules/`), Copilot `.github/instructions/umbra-*.instructions.md`, Antigravity `~/.gemini/config/rules/umbra-*.md` (or `.agents/rules/`). A diff file does not load them by itself.
2. For each changed hunk, check the reject-the-PR rules of those files: the domain core, the framework file, test rules, safety.
3. For each finding give: rule ID, `path:line`, what is wrong, the smallest fix. Cite only rules that apply to that path.
4. Check evidence: a regression test for a fix, the commands and results in the PR text.
5. Rank findings: blocking (a rule violated), then risky, then suggestions. Do not report style the linters already enforce.

## Output

```
BLOCK  FE-CORE-02  src/UserList.tsx:14  fetch() inside the component; move it to a hook.
RISK   BE-CORE-04  api/client.ts:30     no timeout on the outbound call.
OK     tests: regression test test_slugify_unicode fails on main, passes here.
```

## Done when

Every changed file was checked against its rules, and each finding has a rule ID and a fix.
