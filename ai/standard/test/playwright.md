# Playwright

- Scope: `e2e/**`, `**/*.e2e.ts`, `playwright.config.*`.
- Sources: Playwright 1.64.1 (registry https://registry.npmjs.org/@playwright/test/latest, fetched 2026-11-03); reference docs https://playwright.dev/docs/best-practices (not fetched).

## Reject the PR

- **TEST-PW-01** (pw-locators) Locators are user-facing (`getByRole`, `getByLabel`, `getByText`); no CSS or XPath selectors tied to markup.
- **TEST-PW-02** (pw-waits) Web-first assertions (`await expect(locator).toBeVisible()`); no `waitForTimeout`.
- **TEST-PW-03** (pw-isolation) Each test sets up its own state (fixtures, API seeding); no test depends on another.

## Verify

- `playwright test` passes with traces on first retry; `rg -n 'waitForTimeout' e2e` is empty.
