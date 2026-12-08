# Vitest

- Scope: `**/*.test.ts`, `**/*.spec.ts`, `**/*.test.tsx`, `vitest.config.*`.
- Sources: Vitest 5.1.0 (registry https://registry.npmjs.org/vitest/latest, fetched 2026-11-03); reference docs https://vitest.dev (not fetched).

## Reject the PR

- **TEST-VITEST-01** (vitest-timers) Time-dependent tests use `vi.useFakeTimers()` and restore them in `afterEach`.
- **TEST-VITEST-02** (vitest-mocks) `vi.mock` only for modules at the boundary; mocks are reset between tests (`restoreMocks: true`).

## Verify

- `vitest run --coverage` passes with the project's thresholds.
