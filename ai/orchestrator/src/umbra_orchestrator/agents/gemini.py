"""Gemini CLI in headless mode, for the `agy` Profiles in personal Mode: Antigravity's own CLI has
no headless mode this project could verify, so ADR 0053's fallback applies. Flags checked against
`gemini --help` of Gemini CLI 0.72.1 (2026-12-07): -p/--prompt (appended to stdin), -o/--output-
format json (field response), -m/--model, --approval-mode default|auto_edit|yolo|plan,
--include-directories. No effort flag. No schema flag: asked in words, read from the response."""
from __future__ import annotations

from .base import (
    Access,
    Agent,
    AgentError,
    Profile,
    Request,
    last_json_object,
    load_json,
    schema_instruction,
)


class Gemini(Agent):
    name = "agy"
    cli = "gemini"
    tested_version = "0.72.1"

    def argv(self, profile: Profile, req: Request) -> tuple[list[str], str | None]:
        mode = "plan" if req.access is Access.READ else "auto_edit"
        a = ["gemini", "-p", "Follow the instructions above.", "-o", "json", "--approval-mode", mode]
        if profile.model:
            a += ["-m", profile.model]
        for d in req.extra_dirs:
            a += ["--include-directories", str(d)]
        stdin = req.prompt + (schema_instruction(req.schema) if req.schema is not None else "")
        return a, stdin

    def parse(self, stdout: str, req: Request):
        v = load_json(stdout, self.cli)
        if v.get("error"):
            raise AgentError(f"gemini reported an error: {str(v['error'])[:300]}")
        text = str(v.get("response", ""))
        return text, last_json_object(text) if req.schema is not None else None, None
