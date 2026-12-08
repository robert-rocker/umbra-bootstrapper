# Node.js

- Scope: `**/*.ts`, `**/*.js` under `server/`, `api/`, `apps/*-api/`, or a package with a Node server entry.
- Sources: Node.js LTS v26.13.0 (https://nodejs.org/dist/index.json, fetched 2026-11-03, released 2026-10-28); zod 4.6.7 (registry https://registry.npmjs.org/zod/latest, fetched 2026-11-03).

## Reject the PR

- **BE-NODE-01** (node-async) No unhandled promise: every async path is awaited or handled; no `async` callback passed where the caller ignores the promise (`forEach(async …)`).
- **BE-NODE-02** (node-config) Configuration is read and validated once at startup (for example with a zod schema); the process fails fast on a missing variable.
- **BE-NODE-03** (node-lts) The `engines` field and CI use an active LTS release; the lockfile is committed.

## Verify

- `tsc --noEmit`, the linter with `no-floating-promises`, and the test suite pass on the LTS version.
