"""The Active Project's own commands: `setup` once per worktree, `verify` after every change.

Both come from orchestrator.toml when set; otherwise from package.json and its lockfile. They run
with bash in the worktree, with CI=true so test runners do not wait in watch mode.
"""
from __future__ import annotations

import json
import os
import subprocess
from dataclasses import dataclass
from pathlib import Path

from ..agents.base import Runner
from ..settings import Project

# lockfile → (package manager, install command that refuses to change the lockfile)
LOCKFILES = [
    ("pnpm-lock.yaml", "pnpm", "pnpm install --frozen-lockfile"),
    ("yarn.lock", "yarn", "yarn install --frozen-lockfile"),
    ("bun.lock", "bun", "bun install --frozen-lockfile"),
    ("bun.lockb", "bun", "bun install --frozen-lockfile"),
    ("package-lock.json", "npm", "npm ci"),
]
VERIFY_SCRIPTS = ("lint", "typecheck", "test")
TAIL_LINES = 80


def _package_manager(worktree: Path) -> tuple[str, str | None]:
    for lockfile, pm, install in LOCKFILES:
        if (worktree / lockfile).exists():
            return pm, install
    return "npm", "npm install" if (worktree / "package.json").exists() else None


def setup_commands(project: Project, worktree: Path) -> list[str]:
    if project.setup is not None:
        return list(project.setup)
    _, install = _package_manager(worktree)
    return [install] if install else []


def verify_commands(project: Project, worktree: Path) -> list[str]:
    """Empty when nothing is configured and package.json has none of the scripts: the Run is then
    Blocked, because a commit nobody checked is not Verification."""
    if project.verify is not None:
        return list(project.verify)
    try:
        scripts = json.loads((worktree / "package.json").read_text(encoding="utf-8")).get("scripts", {})
    except (FileNotFoundError, ValueError):
        return []
    pm, _ = _package_manager(worktree)
    return [f"{pm} run {s}" for s in VERIFY_SCRIPTS if s in scripts]


@dataclass(frozen=True)
class Result:
    ok: bool
    command: str = ""  # the first that failed
    output: str = ""   # its last lines

    def describe(self) -> str:
        return f"`{self.command}` failed:\n{self.output}"


def run(commands: list[str], cwd: Path, runner: Runner = subprocess.run, timeout_s: int = 1800) -> Result:
    """In order; stops at the first failure."""
    env = {**os.environ, "CI": "true"}
    for cmd in commands:
        try:
            p = runner(["bash", "-c", cmd], cwd=cwd, env=env, capture_output=True, text=True, timeout=timeout_s)
        except subprocess.TimeoutExpired:
            return Result(False, cmd, f"timed out after {timeout_s} s")
        if p.returncode != 0:
            out = ((p.stdout or "") + (p.stderr or "")).strip().splitlines()[-TAIL_LINES:]
            return Result(False, cmd, "\n".join(out) or f"exit {p.returncode}")
    return Result(True)
