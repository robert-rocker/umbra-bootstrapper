# Next.js

- Scope: `app/**`, `pages/**`, `next.config.*`, `middleware.*`.
- Sources: Next.js 16.4.5 (registry https://registry.npmjs.org/next/latest, fetched 2026-11-03), reference docs https://nextjs.org/docs (not fetched)

## Reject the PR

- **FE-NEXT-01** (server-client) Components are Server Components by default; `"use client"` only where state, effects or browser APIs are needed, as low in the tree as possible.
- **FE-NEXT-02** (server-secrets) Secrets and server-only modules never reach client code: only `NEXT_PUBLIC_` variables are read in client components.
- **FE-NEXT-03** (server-actions) Server Actions and route handlers validate input with a schema and check authorization before acting.

## Patterns

- Fetch on the server in Server Components or route handlers; pass serializable props down.
- Use the framework's caching and revalidation explicitly; state the choice in the PR.

## Verify

- `next build` passes; no client bundle imports a server-only module.
