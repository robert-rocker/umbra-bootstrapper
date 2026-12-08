# Containers (Docker, Compose)

- Scope: `Dockerfile*`, `**/*.dockerfile`, `compose*.yml`, `docker-compose*.yml`, `.dockerignore`.
- Sources: Docker Compose v5.7.0 (https://api.github.com/repos/docker/compose/releases/latest, fetched 2026-11-03); reference docs https://docs.docker.com/build/building/best-practices/ (not fetched).

## Reject the PR

- **OPS-CTR-01** (pinning) Base images are pinned by digest (`image@sha256:…`) with the tag in a comment; no `latest`.
- **OPS-CTR-02** (ctr-user) Containers run as a non-root user unless the PR states why not; no secrets in `ENV`, `ARG` or layers.
- **OPS-CTR-03** (ctr-health) Services define a health check; Compose services define resource limits.
- **OPS-CTR-04** (ctr-promote) The same image is promoted across environments; configuration differs by environment variables, not by rebuilds.

## Verify

- `hadolint` passes; `docker compose config` is valid; `rg -n 'FROM [^@]+$' Dockerfile*` is empty.
