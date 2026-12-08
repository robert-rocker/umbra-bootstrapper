# React

- Scope: `**/*.tsx`, `**/*.jsx`.
- Sources: React 19.3.1 (registry https://registry.npmjs.org/react/latest, fetched 2026-11-03), reference docs https://react.dev/reference/react (not fetched)

## Reject the PR

- **FE-REACT-01** (hooks) Hooks are called at the top level of components or custom hooks only, and effect dependency arrays are complete (`eslint-plugin-react-hooks` passes).
- **FE-REACT-02** (effects) No `useEffect` for derived state or for event responses: compute during render, or handle in the event. Effects synchronize with external systems only.
- **FE-REACT-03** (keys) List items have a stable identity `key`, never the array index for lists that reorder or change.

## Patterns

- Data fetching in a custom hook or the framework's loader (`use(promise)` with Suspense where the app supports it).
- Lift state to the lowest common owner; keep components pure.

## Anti-patterns

- `useEffect(() => setX(f(y)), [y])`; prop drilling through five levels instead of composition or context.

## Verify

- `eslint` with `react-hooks` passes; React Testing Library tests query by role.
