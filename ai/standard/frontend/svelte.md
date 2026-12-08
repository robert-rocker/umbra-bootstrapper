# Svelte

- Scope: `**/*.svelte`, `**/*.svelte.ts`, `**/*.svelte.js`.
- Sources: Svelte 5.57.3 (registry https://registry.npmjs.org/svelte/latest, fetched 2026-11-03), reference docs https://svelte.dev/docs/svelte (not fetched)

## Reject the PR

- **FE-SVELTE-01** (runes) New code uses runes: `$state`, `$derived` for derived values, `$props`. No legacy `export let` or `$:` in new components.
- **FE-SVELTE-02** (effects) `$effect` only to synchronize with something outside Svelte (DOM APIs, third-party libraries); derived values use `$derived`.
- **FE-SVELTE-03** (each-keys) `{#each}` over lists that change has a keyed expression `(item.id)`.

## Patterns

- Shared state in `.svelte.ts` modules exporting functions or classes with `$state` fields.

## Verify

- `svelte-check` passes; components tested with Vitest and Testing Library.
