---
name: resume
description: Resume from a handoff or plan: verify the recorded state against the repo, then continue with the next step only.
---
# Resume

## Steps

1. Read the handoff or plan. Compare its git state with the repo now (`git log -1`, `git status`). Report every difference before acting.
2. Re-run the checks the handoff says passed. If one fails, stop and report it.
3. Do the next step only. Stop at its gate.

## Output

"State matches" or the list of differences, then the result of the next step.
