# context

A local vector context DB (ChromaDB with fastembed) and an MCP server, so Claude Code can search a repository by meaning. It is a uv project, and it is optional and personal-only: work mode registers no MCP server.

```sh
uv sync --directory context
uv run --directory context indexer.py index --repo ~/src/my-app --collection my-app
uv run --directory context indexer.py search "where is auth handled" --collection my-app
claude mcp add --scope user context-db -- uv run --directory "$PWD/context" server.py
```
