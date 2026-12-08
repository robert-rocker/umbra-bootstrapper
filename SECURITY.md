# Security

## Report a vulnerability

Report it privately through GitHub: **Security → Report a vulnerability** on this repository. Please do not open a public issue for it.

Say what is affected, how to reproduce it, and what an attacker could do. You get an answer within two weeks.

## In scope

- `install.sh` and `install.ps1`: a way to make them install a file whose sha256 does not match the release's `checksums.txt`, or write outside the user's own directories.
- `umbra apply` and `umbra mode set`: anything that runs a command the user did not ask for, or writes a file the plan did not show.
- Work Mode: a way to get a personal AI tool, a personal account or an external MCP server onto a machine in work Mode.
- The Orchestrator: a way for a JIRA Ticket's text to make an Agent push, write outside its worktree, or write to JIRA beyond the Claim.
- The AI-Standard's rules, if one could lead an Agent to leak secrets or run destructive commands.

## Supported versions

The latest release.

## What the project does

- Every release asset is listed in `checksums.txt`, and the installers stop on a mismatch.
- Releases carry build provenance (`gh attestation verify`).
- CI actions are pinned by commit.
- The installers and `umbra` send no data anywhere; the Orchestrator talks only to your JIRA and runs only the Agent CLIs you installed.
