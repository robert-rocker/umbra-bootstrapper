---
name: plan
description: Turn a request or a hand-written draft into a plan with gates and a routing block per task; stop for approval before any change.
---
# Plan with gates

Use when the user asks for a plan, or before any change that spans more than one file.

## Inputs

The request or draft, the repo, and any constraints the user named.

## Steps

1. Read the request, and the files it touches. List what you do not know; ask only what the files cannot answer.
2. Write the plan to `PLAN.md` (or the path the user names) with:
   - **Goal** and **non-goals**, one line each.
   - **Requirements**, numbered. Every later decision cites one.
   - **Tasks**, numbered. Each task has: files, change, test that proves it, gate, rollback. Each task ends with one routing line:
     ```
     Route: domain=<frontend|backend|ops|test|docs> size=<S|M|L> risk=<low|med|high> tests=<none|unit|e2e> mode=<personal|work>
     ```
   - **Gates**: what must be true before the next task starts (tests green, user approval).
   - **Open questions**, each with your recommended answer.
3. Offer a worktree for the work (`git worktree add`) and check the target branch.
4. Stop. Print `PLAN READY (awaiting approval)`. Do not edit code until the user approves the plan or named tasks.

## Output

The plan file, and `um ai route <plan>`: the recommended agent and profile for each task, with the reason.

## Done when

Every task has a routing line, a test and a rollback, and the user approved.
