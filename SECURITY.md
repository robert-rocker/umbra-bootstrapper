# Security

## Report a vulnerability

Report it privately through GitHub: **Security → Report a vulnerability** on this repository. Please do not open a public issue for it.

Say what is affected, how to reproduce it, and what an attacker could do. You get an answer within two weeks.

## In scope

- `install.sh` and everything under `env/`: anything that runs a command the user did not ask for, runs as root when it should not, or writes outside the home directory beyond packages.
- The download checks: a way to make the installer accept a file whose sha256, signature or provenance does not match.
- `umbra-setup` and its release pipeline.
- The work profile: a way to get a personal AI tool, a personal account or an external MCP server onto a machine installed with `--profile work`.

## Supported versions

The latest release, and `main`.

## What the project does

- `umbra-setup` releases carry sha256 checksums, a keyless cosign signature, SBOMs and build provenance. The README shows how to [verify one](README.md#verify-umbra-setup).
- Release binaries and chezmoi are pinned and sha256-checked; a mismatch stops the install.
- CI actions are pinned by commit.
- The installer sends no data anywhere.

## Known limits

- The quick command follows the `main` branch. Use `UM_BRANCH=<tag>` for a fixed version.
- Some vendor installers (rustup, uv, fnm and a few others) are fetched from the vendor's own script and are not pinned yet.
- The `v1.0.0` git tags are not signed. For 1.0.0, the signature is the cosign signature on the release assets (see [verify one](README.md#verify-umbra-setup)). Tags are signed from 1.0.1 on.
