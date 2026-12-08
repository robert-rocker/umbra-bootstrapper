"""GitHub Copilot CLI in prompt mode. Flags checked against `copilot --help` and `copilot help
permissions` of Copilot CLI 1.0.122 (2026-12-07): -p/--prompt, -s/--silent (the answer only),
--no-color, --model, --reasoning-effort, --disable-builtin-mcps, --add-dir, --allow-tool and
--deny-tool (deny wins). In prompt mode a tool no rule allows is denied; read-only commands run.
It has no schema flag: the schema is asked for in words and read from the last ```json block."""
from __future__ import annotations

from .base import (
    Access,
    Agent,
    AgentError,
    Profile,
    Request,
    last_json_object,
    schema_instruction,
)

MAX_PROMPT = 120_000  # bytes: the prompt is one argument, and Linux caps one at 128 KiB


class Copilot(Agent):
    name = "copilot"
    cli = "copilot"
    tested_version = "1.0.122"

    def argv(self, profile: Profile, req: Request) -> tuple[list[str], str | None]:
        prompt = req.prompt + (schema_instruction(req.schema) if req.schema is not None else "")
        if len(prompt.encode()) > MAX_PROMPT:
            raise AgentError(f"the prompt is {len(prompt.encode())} bytes; copilot takes it as one argument, "
                             f"at most {MAX_PROMPT}")
        a = ["copilot", "-p", prompt, "-s", "--no-color", "--disable-builtin-mcps"]
        if req.access is Access.READ:
            a += ["--deny-tool=write"]
        else:
            a += ["--allow-tool=write", "--deny-tool=shell"]
        if profile.model:
            a += ["--model", profile.model]
        if profile.effort:
            a += ["--reasoning-effort", profile.effort]
        for d in req.extra_dirs:
            a += ["--add-dir", str(d)]
        return a, None

    def parse(self, stdout: str, req: Request):
        text = stdout.strip()
        return text, last_json_object(text) if req.schema is not None else None, None
