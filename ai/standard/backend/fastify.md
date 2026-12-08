# Fastify

- Scope: Fastify servers and plugins (`**/plugins/**`, `**/routes/**`, files that call `fastify()`).
- Sources: Fastify 5.12.8 (registry https://registry.npmjs.org/fastify/latest, fetched 2026-11-03); reference docs https://fastify.dev/docs/latest/ (not fetched).

## Reject the PR

- **BE-FASTIFY-01** (fastify-schema) Every route declares JSON schemas for body, params, query and response; serialization uses the response schema.
- **BE-FASTIFY-02** (fastify-plugins) Shared state is added with plugins and `decorate`, respecting encapsulation (`fastify-plugin` only where sharing is intended).

## Verify

- Tests use `fastify.inject()` for each route, including a schema violation.
