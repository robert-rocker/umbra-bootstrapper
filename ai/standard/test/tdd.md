# TDD and test rules

- Scope: every change with behavior (global test rules; path-scoped to test files: `**/*.test.*`, `**/*.spec.*`, `**/test_*.py`, `**/*_test.py`, `**/*Test.java`, `tests/**`, `e2e/**`).
- Sources: Umbra housecleaning decisions 21, 53 and the operator's release rule (2026-11-03).

## Reject the PR

- **TEST-TDD-01** (test-first) In TDD mode a failing test precedes the change; a bug fix includes a regression test that fails without the fix.
- **TEST-TDD-02** (behavior) Tests assert behavior through public outputs and rendered DOM, not private members or internal state. Mock at the boundary (HTTP, clock, queue), never your own collaborators; prefer fakes.
- **TEST-TDD-03** (deterministic) No real network, no fixed `sleep`/`setTimeout` waits, no order dependence or shared mutable state; time and randomness are controlled.
- **TEST-TDD-04** (no-disabled) No `.only`, no `skip`/`xit` without a linked issue, no commented-out assertions, no deleted tests to turn CI green; coverage on changed lines does not drop.
- **TEST-TDD-05** (boundaries) A contract change has a contract test; persistence and messaging changes have integration tests against real dependencies (Testcontainers).

## Release rule

A POC needs no tests. A release needs 80% coverage of the agreed test plan and passing E2E tests.

## Verify

- The commit order or the plan shows the failing test first; `rg -n '\.only\(|\bxit\(|@pytest\.mark\.skip\b|@Disabled' ` is empty or each hit links an issue.
