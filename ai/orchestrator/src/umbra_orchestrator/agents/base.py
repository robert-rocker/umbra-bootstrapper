"""The Agent Adapter's interface: one Request in, one Reply out, whatever the CLI (ADR 0053).

Agents hold no state between calls: each Request carries the whole prompt. The Gate, not the
Profile, decides whether the Agent may edit files: READ for Identification and Planning, EDIT for
Verification. No Agent ever runs with its permission checks bypassed or with an MCP server.
"""
from __future__ import annotations

import json
import re
import subprocess
import time
from collections.abc import Callable
from dataclasses import dataclass, field
from enum import Enum
from pathlib import Path
from typing import Any

from pydantic import BaseModel, ConfigDict


class AgentError(Exception):
    """An Agent could not be run, or its answer could not be used; the message says why."""


class Access(Enum):
    READ = "read"  # look, do not touch: plan or read-only mode
    EDIT = "edit"  # edit files in the working directory; still no shell, no bypass


class Profile(BaseModel):
    """A named choice of Agent, model, effort and permission mode (ai/profiles/profiles.toml)."""
    model_config = ConfigDict(extra="ignore", frozen=True)
    name: str
    agent: str
    model: str = ""
    effort: str = ""
    permission_mode: str = ""


@dataclass(frozen=True)
class Request:
    prompt: str
    cwd: Path
    access: Access = Access.READ
    schema: dict[str, Any] | None = None  # a JSON Schema the answer must follow
    extra_dirs: list[Path] = field(default_factory=list)  # read as context: other Active Projects
    timeout_s: int = 1800


@dataclass(frozen=True)
class Reply:
    agent: str
    text: str
    data: dict[str, Any] | None
    cost_usd: float | None
    seconds: float
    argv: list[str]


Runner = Callable[..., subprocess.CompletedProcess]


class Agent:
    """One implementation per CLI. Subclasses build the command line and read the output."""

    name: str = ""
    cli: str = ""
    tested_version: str = ""  # the CLI version whose --help the flags were checked against

    def argv(self, profile: Profile, req: Request) -> tuple[list[str], str | None]:
        """The command line, and what to write to its stdin (None: nothing)."""
        raise NotImplementedError

    def parse(self, stdout: str, req: Request) -> tuple[str, dict[str, Any] | None, float | None]:
        """The answer's text, its structured data (when req.schema asks for it), and its cost."""
        raise NotImplementedError

    def run(self, profile: Profile, req: Request, runner: Runner = subprocess.run) -> Reply:
        argv, stdin = self.argv(profile, req)
        start = time.monotonic()
        try:
            p = runner(argv, input=stdin, cwd=req.cwd, capture_output=True, text=True, timeout=req.timeout_s)
        except FileNotFoundError:
            raise AgentError(f"{self.cli} is not installed (or not on PATH)") from None
        except subprocess.TimeoutExpired:
            raise AgentError(f"{self.cli} timed out after {req.timeout_s} s") from None
        if p.returncode != 0:
            tail = (p.stderr or p.stdout or "").strip().splitlines()[-3:]
            raise AgentError(f"{self.cli} exited {p.returncode}: {' / '.join(tail) or 'no output'}")
        text, data, cost = self.parse(p.stdout, req)
        if req.schema is not None:
            if data is None:
                raise AgentError(f"{self.cli} gave no structured output; its answer began: {text[:200]!r}")
            check_required(data, req.schema, self.cli)
        return Reply(self.name, text, data, cost, time.monotonic() - start, argv)


# --- helpers for CLIs without a schema flag ---------------------------------------------------

def schema_instruction(schema: dict[str, Any]) -> str:
    return ("\n\nEnd your answer with one JSON object, in a ```json block, that follows this JSON Schema:\n"
            + json.dumps(schema))


_FENCE = re.compile(r"```(?:json)?\s*\n(.*?)\n```", re.DOTALL)


def last_json_object(text: str) -> dict[str, Any] | None:
    """The last ```json block of text, else text itself, when it is a JSON object."""
    for candidate in [*reversed(_FENCE.findall(text)), text.strip()]:
        try:
            v = json.loads(candidate)
        except ValueError:
            continue
        if isinstance(v, dict):
            return v
    return None


def check_required(data: dict[str, Any], schema: dict[str, Any], cli: str) -> None:
    """The top-level `required` keys only: Claude validates the whole schema itself; for the other
    CLIs the Gate's own model validates the rest (M3.3)."""
    missing = [k for k in schema.get("required", []) if k not in data]
    if missing:
        raise AgentError(f"{cli}'s structured output lacks {', '.join(missing)}")


def load_json(stdout: str, cli: str) -> dict[str, Any]:
    try:
        v = json.loads(stdout)
    except ValueError:
        raise AgentError(f"could not read {cli}'s JSON output; it began: {stdout[:200]!r}") from None
    if not isinstance(v, dict):
        raise AgentError(f"could not read {cli}'s JSON output: not an object")
    return v
