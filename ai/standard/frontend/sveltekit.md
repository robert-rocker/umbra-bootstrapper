# SvelteKit

- Scope: `src/routes/**`, `src/hooks.*`, `svelte.config.*`.
- Sources: SvelteKit 3.1.1 (registry https://registry.npmjs.org/@sveltejs/kit/latest, fetched 2026-11-03), reference docs https://svelte.dev/docs/kit (not fetched)

## Reject the PR

- **FE-KIT-01** (load-io) Data comes from `load` functions or form actions; components do not fetch on mount what `load` can provide.
- **FE-KIT-02** (server-only) Secrets and database access only in `+page.server.ts`, `+layout.server.ts`, `+server.ts` or `$lib/server/**`.
- **FE-KIT-03** (actions) Form actions validate input with a schema and return `fail()` with field errors.

## Verify

- `svelte-kit sync && svelte-check` and `vite build` pass; E2E tests cover each form action.
