"""Claude Code in print mode. Flags checked against `claude --help` of Claude Code 2.1.339
(2026-12-07): -p/--print, --output-format json (fields result, is_error, total_cost_usd,
structured_output), --json-schema, --model, --effort, --permission-mode, --strict-mcp-config,
--no-session-persistence, --add-dir. The prompt goes on stdin, so its length is not an issue."""
from __future__ import annotations

import json

from .base import Access, Agent, AgentError, Profile, Request, load_json

EDIT_MODES = {"acceptEdits", "auto"}  # what a Profile may ask for when the Gate edits; never bypassPermissions


class Claude(Agent):
    name = "claude"
    cli = "claude"
    tested_version = "2.1.339"

    def argv(self, profile: Profile, req: Request) -> tuple[list[str], str | None]:
        if req.access is Access.READ:
            mode = "plan"
        else:
            mode = profile.permission_mode if profile.permission_mode in EDIT_MODES else "acceptEdits"
        a = ["claude", "-p", "--output-format", "json", "--permission-mode", mode,
             "--strict-mcp-config", "--no-session-persistence"]
        if profile.model:
            a += ["--model", profile.model]
        if profile.effort:
            a += ["--effort", profile.effort]
        for d in req.extra_dirs:
            a += ["--add-dir", str(d)]
        if req.schema is not None:
            a += ["--json-schema", json.dumps(req.schema)]
        return a, req.prompt

    def parse(self, stdout: str, req: Request):
        v = load_json(stdout, self.cli)
        text = str(v.get("result", ""))
        if v.get("is_error"):
            raise AgentError(f"claude reported an error: {text[:300]}")
        data = v.get("structured_output")
        return text, data if isinstance(data, dict) else None, v.get("total_cost_usd")
