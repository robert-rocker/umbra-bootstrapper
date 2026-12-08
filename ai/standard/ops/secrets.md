# Secrets and environments

- Scope: `.env*`, `*.tfvars`, `values*.yaml`, `config/**`, CI files; any file that configures an environment.
- Sources: Umbra housecleaning decisions 16, 20, 52 (2026-11-03); reference docs https://cheatsheetseries.owasp.org/cheatsheets/Secrets_Management_Cheat_Sheet.html (not fetched).

## Reject the PR

- **OPS-SEC-01** (secret-store) No secret in plain text in the repo, images, Compose or values files. Secrets come from a secret manager or the CI secret store and can rotate without a deploy.
- **OPS-SEC-02** (iac) Infrastructure changes are code; no manual console change without a follow-up PR.
- **OPS-SEC-03** (least-privilege) No wildcard permissions, no shared service accounts, no public exposure without a written reason.

## Verify

- A secret scan of the diff is clean; `.env*` other than `.env.example` is ignored.
