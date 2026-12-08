# Frontend core

- Scope: frontend source, whatever the framework: `*.tsx`, `*.jsx`, `*.svelte`, `*.vue`, `*.html`, styles, and TypeScript under `src/app/`, `src/components/`, `src/routes/`, `src/lib/`, `app/`, `pages/`, `components/`.
- Sources: TypeScript 7.0.2 (registry https://registry.npmjs.org/typescript/latest, fetched 2026-11-03); reference docs (not fetched): TypeScript `strict` https://www.typescriptlang.org/tsconfig#strict; WCAG 2.2 https://www.w3.org/TR/WCAG22/

## Reject the PR

- **FE-CORE-01** (typing) TypeScript `strict` stays on. No `any`, no `@ts-ignore`/`@ts-expect-error` without a one-line reason, no `as` cast to silence the compiler.
- **FE-CORE-02** (view-io) No data fetching or business logic inside view components. I/O lives in a service, store, loader or hook; views render state and emit events.
- **FE-CORE-03** (a11y) Every interactive element is reachable and usable by keyboard, has an accessible name, and text meets WCAG AA contrast (4.5:1).
- **FE-CORE-04** (behavior-tests) A new user-visible behavior ships with a component or E2E test that asserts what the user sees.
- **FE-CORE-05** (errors-ui) Failures are handled and shown; no empty `catch` and no promise without error handling.

## Patterns

- API responses are typed DTOs, mapped to domain models at the data-access edge.
- Use semantic HTML first (`<button>`, `<label for>`, landmarks); ARIA only to fill gaps.

## Anti-patterns

- `fetch()` in a click handler of a view; `onClick` on a `<div>`.

## Verify

- `tsc --noEmit` (or the framework's check) passes with `strict`.
- `rg -n ': any\b|@ts-ignore' src` is empty or each hit has a reason.
- Component/E2E tests cover the new behavior; an a11y check (for example axe in Playwright) passes.
