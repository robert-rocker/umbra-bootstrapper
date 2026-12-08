# NestJS

- Scope: `**/*.module.ts`, `**/*.controller.ts`, `**/*.service.ts`, `**/*.dto.ts` in a NestJS app.
- Sources: NestJS 12.3.2 (registry https://registry.npmjs.org/@nestjs/core/latest, fetched 2026-11-03); reference docs https://docs.nestjs.com (not fetched).

## Reject the PR

- **BE-NEST-01** (nest-validation) Every controller input is a DTO validated by a global `ValidationPipe` with `whitelist` and `forbidNonWhitelisted` (or a zod pipe).
- **BE-NEST-02** (nest-layers) Controllers map HTTP to calls; logic lives in providers; providers depend on interfaces injected by tokens, not on concrete infrastructure.
- **BE-NEST-03** (nest-errors) Errors leave through an exception filter that writes Problem Details.

## Verify

- E2E tests with `@nestjs/testing` and supertest cover each endpoint, including invalid input.
