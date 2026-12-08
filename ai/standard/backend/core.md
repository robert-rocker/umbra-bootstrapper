# Backend core

- Scope: any server code (`server/**`, `api/**`, `src/**/*.controller.*`, `**/views.py`, `**/*Controller.java`, migrations), whatever the framework.
- Sources: RFC 9457 Problem Details (reference https://www.rfc-editor.org/rfc/rfc9457, not fetched); OpenAPI 3.1 (reference https://spec.openapis.org/oas/v3.1.0, not fetched).

## Reject the PR

- **BE-CORE-01** (contract) The contract is the source of truth: an API or event change updates its schema (OpenAPI, AsyncAPI, protobuf) in the same PR. Breaking changes get a new version or an expand/contract path.
- **BE-CORE-02** (input) Every input is parsed and validated at the edge by a schema (DTO, serializer, Bean Validation); queries are parameterized; authorization is checked per resource and action.
- **BE-CORE-03** (dual-writes) No dual writes: a database write plus a publish uses a transactional outbox or equivalent; retryable writes take idempotency keys; multi-step changes are atomic or an explicit saga with compensation.
- **BE-CORE-04** (bounded) Every outbound call has a timeout, and retries with backoff and jitter only where safe; every list endpoint is paginated; no N+1 queries; queues have dead-letter queues.
- **BE-CORE-05** (errors) Errors use one shape (RFC 9457 Problem Details), never leak stack traces or internals, and are never swallowed; a failure never returns 2xx. Correlation and trace IDs propagate across every hop.
- **BE-CORE-06** (migrations) A schema change has a migration that is reviewable and reversible (expand → migrate → contract), compatible with the previous release.

## Anti-patterns

- `catch (e) {}`; `SELECT * FROM t WHERE id = '${id}'`; an endpoint that returns all rows.

## Verify

- Contract tests or schema diff in CI; integration tests against real dependencies (Testcontainers); `rg -n 'catch *\([^)]*\) *\{ *\}'` is empty.
