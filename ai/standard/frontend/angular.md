# Angular

- Scope: `**/*.component.ts`, `**/*.component.html`, `src/app/**/*.service.ts`, `**/*.directive.ts`, `**/*.pipe.ts`, `**/*.store.ts`.
- Sources: Angular 22.2.4 (registry https://registry.npmjs.org/@angular/core, fetched 2026-11-03; published 2026-10-29), reference docs https://angular.dev (not fetched)

## Reject the PR

- **FE-ANG-01** (subscriptions) No leaking or nested subscriptions. A `.subscribe()` in a component or directive uses `takeUntilDestroyed()`; prefer `toSignal()` or the `async` pipe. Compose with `switchMap`, `concatMap` or `exhaustMap`, chosen for its cancellation behavior.
- **FE-ANG-02** (state-flow) State flows one way: `signal()` for source state, `computed()` or `linkedSignal()` for derived state, `resource()`/`httpResource()` for async reads. `effect()` only to bridge a third-party API without signals. Services expose state read-only (`.asReadonly()` or an `Observable`).
- **FE-ANG-03** (angular-typing) `strictTemplates` stays on with `strict`; no `!` non-null assertion on data that can be absent. Reactive forms are typed (`NonNullableFormBuilder`); prefer Signal forms where the version supports them.
- **FE-ANG-04** (component-contract) Components are standalone, `ChangeDetectionStrategy.OnPush` and zoneless-safe; `inject()` over constructor injection; `input()`/`output()`/`model()` over decorators; `@if`/`@for`/`@switch` control flow; every `@for` has an identity `track`, not `$index`, for lists that change.
- **FE-ANG-05** (angular-io) No `HttpClient` in components; data access lives in services or facades. No `catchError(() => EMPTY)` that hides a failure.

## Patterns

- Feature folders with a facade service; components bind to signals from it.

## Verify

- `ng build` and `ng lint` pass; tests render with `TestBed` and component harnesses, not private members.
