---
name: gated-run
description: Write a run prompt for a long task: numbered parts, a gate per part, stop conditions, approvals and a fixed output block.
---
# Gated-run template

Use for work that takes several sessions or touches several repos.

## Template

```
# <RUN NAME> · <goal in one line>

## 1. Context        what exists, what is wrong, links
## 2. Locked rules   numbered, e.g. H1 nothing irreversible without approval
## 3. Parts
### Part N · <name> (research | interview | planning | implementation)
1. steps
**Gate N:** checkable conditions; the part is not done until they hold.
## 4. Stop conditions  S1 missing tool → BLOCKED with the install command; S2 a gate fails twice → FAIL with the last 30 lines; …
## 5. Approvals      the plan ends with "PLAN READY (awaiting approval)"; unapproved parts never run
## 6. Output contract
=== PART N · PASS ===
changed: …
gate: …
commit: …
```

## Steps

1. Fill the template from the user's goal. Keep one commit per part per repo.
2. Give every gate a command or a file to check.
3. Stop and show the prompt; the user runs it.
