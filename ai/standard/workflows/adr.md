---
name: adr
description: Record an architecture decision as a numbered ADR with context, decision, consequences and when to revisit it.
---
# Write an ADR

## Inputs

The decision, the options considered, who decided, and the ADR directory (default `docs/adr/`).

## Steps

1. Take the next free number. Never reuse or delete an ADR; a new one supersedes an old one by saying so.
2. Write `NNNN-<slug>.md`:
   ```
   # NNNN · Title
   - Status: Proposed
   - Date: YYYY-MM-DD
   ## Context
   ## Decision
   ## Consequences
   ## Revisit when
   ```
3. Short sentences. Name the options rejected and why in Context.
4. Add it to the ADR index. The status becomes Accepted only when the user says so.

## Output

The ADR file and the index line.
