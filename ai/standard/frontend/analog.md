# Analog

- Scope: `src/app/pages/**`, `src/server/**`, `vite.config.*` of an Analog app.
- Sources: Analog 2.9.5 (registry https://registry.npmjs.org/@analogjs/platform/latest, fetched 2026-11-03), reference docs https://analogjs.org/docs (not fetched)

## Reject the PR

- **FE-ANALOG-01** (analog-routes) Pages live under `src/app/pages/` with file-based routes; server data comes from `.server.ts` load functions, not from component fetches.
- **FE-ANALOG-02** (analog-api) API routes in `src/server/routes/` validate input with a schema and never return stack traces.

## Verify

- `vite build` (SSR and client) passes; the Angular rules apply to components.
