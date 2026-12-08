# GitHub Actions

- Scope: `.github/workflows/*.yml`, `.github/workflows/*.yaml`, `action.yml`.
- Sources: actions/checkout v7.0.1 (https://api.github.com/repos/actions/checkout/releases/latest, fetched 2026-11-03, released 2026-07-20); reference docs https://docs.github.com/en/actions/security-for-github-actions/security-guides/security-hardening-for-github-actions (not fetched).

## Reject the PR

- **OPS-GHA-01** (pinning) Every third-party action is pinned to a full commit SHA, with the version in a comment (`uses: actions/checkout@<sha> # v7.0.1`).
- **OPS-GHA-02** (gha-permissions) Every workflow sets `permissions:` to the least it needs (start from `contents: read`).
- **OPS-GHA-03** (gha-secrets) Secrets come from `secrets.*` or OIDC, never echoed; `pull_request_target` never checks out untrusted code.

## Verify

- `rg -n 'uses: [^ ]+@(v[0-9]|main|master|latest)' .github/workflows` is empty; `actionlint` passes.
