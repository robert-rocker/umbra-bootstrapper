# Work mode

- Scope: sessions where Umbra AI is set up with mode `work` (global layer, always loaded). Cannot be overridden.
- Sources: Umbra ADR 0007 (work-mode AI tools); housecleaning decisions 13, 47 (2026-11-03).

## Reject the PR

- **GL-WRK-01** (work-tools) In work mode use only the tools company policy allows: the company's Copilot and the company's Claude Code account, and local models without network access. Never a personal AI account.
- **GL-WRK-02** (work-data) No external MCP server, no connection to a personal account, no personal vault content in prompts. The vault is read from `work-readable/` only; the only writes are tasks and habits.
- **GL-WRK-03** (work-identity) Commits to company projects use the company email that setup recorded locally.

## Verify

- `um ai status` shows mode `work` and only the allowed agents.
- `git config user.email` in a company repo is the company address.
