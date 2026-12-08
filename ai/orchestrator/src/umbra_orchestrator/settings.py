"""What every Orchestrator process reads first: the Mode, orchestrator.toml, secrets.env, paths.

Plan: docs/plans/consolidation.md §4. The Mode is the environment's, written by `umbra` (ADR 0055);
nothing here writes it, and UM_MODE does not override it.
"""
from __future__ import annotations

import os
import stat
import tomllib
from pathlib import Path
from typing import Literal

from pydantic import (
    BaseModel,
    ConfigDict,
    Field,
    SecretStr,
    ValidationError,
    field_validator,
    model_validator,
)

Mode = Literal["personal", "work"]
EXAMPLE = "ai/orchestrator/orchestrator.example.toml"


class SettingsError(Exception):
    """A setting is missing or wrong; the message says what to do."""


# --- paths ------------------------------------------------------------------------------------

def _home() -> Path:
    return Path(os.environ.get("HOME") or Path.home())


def config_dir() -> Path:
    return Path(os.environ.get("XDG_CONFIG_HOME") or _home() / ".config") / "umbra"


def state_dir() -> Path:
    """Umbra's state directory, shared with the engine (the Orchestrator runs on Linux and WSL)."""
    return Path(os.environ.get("XDG_STATE_HOME") or _home() / ".local" / "state") / "umbra"


def config_path() -> Path:
    return config_dir() / "orchestrator.toml"


def secrets_path() -> Path:
    return config_dir() / "secrets.env"


def db_path() -> Path:
    return state_dir() / "orchestrator.sqlite3"


UI_PORT = 8501  # notifications link to http://localhost:8501/?run=<id>


# --- the Mode ---------------------------------------------------------------------------------

def read_mode() -> Mode:
    """The environment's Mode; SettingsError when it has none or the file is garbled."""
    p = state_dir() / "mode"
    try:
        m = p.read_text(encoding="utf-8").strip()
    except FileNotFoundError:
        raise SettingsError("this environment has no Mode: run `umbra mode set personal|work` (ADR 0055)") from None
    if m not in ("personal", "work"):
        raise SettingsError(f"{p} holds {m!r}, not personal or work: run `umbra mode set personal|work`")
    return m  # type: ignore[return-value]


# --- orchestrator.toml ------------------------------------------------------------------------

class _Strict(BaseModel):
    model_config = ConfigDict(extra="forbid", frozen=True)


class Jira(_Strict):
    url: str
    project: str  # the JIRA project key; required, so no company key lives in the code
    label: str = "agent-ok"
    status: str = "Open"  # the Scout looks only at unassigned Tickets in this status
    ac_field: str | None = None  # the Acceptance Criteria custom field, e.g. "customfield_10050"
    poll_minutes: int = Field(5, ge=1)
    transport: Literal["rest", "mcp"] = "rest"  # mcp: Atlassian's server, company account only (ADR 0056)

    @field_validator("url")
    @classmethod
    def _http(cls, v: str) -> str:
        if not v.startswith(("https://", "http://")):
            raise ValueError("must start with https://")
        return v.rstrip("/")

    @property
    def cloud(self) -> bool:
        """Atlassian Cloud signs in with email and API token (REST v3); Server and Data Center
        with a personal access token (REST v2)."""
        return self.url.split("://", 1)[1].split("/", 1)[0].endswith(".atlassian.net")


class Profiles(_Strict):
    """The Agent Profile each Gate runs with (`um ai profile ls`)."""
    identification: str = "deep"
    planning: str = "deep"
    verification: str = "build"


class Project(_Strict):
    """An Active Project: a local clone the Coder may change, matched by name, alias or keyword."""
    name: str = Field(min_length=1)
    path: Path
    aliases: list[str] = []
    keywords: list[str] = []
    setup: list[str] | None = None  # run once in a new worktree; None: install from the lockfile
    verify: list[str] | None = None  # None: package.json's lint, typecheck and test scripts

    @field_validator("path", mode="before")
    @classmethod
    def _expand(cls, v: object) -> object:
        return Path(str(v)).expanduser()


class Config(_Strict):
    jira: Jira
    profiles: Profiles = Profiles()
    projects: list[Project] = []

    @model_validator(mode="after")
    def _unique(self) -> Config:
        seen: set[str] = set()
        for p in self.projects:
            if p.name in seen:
                raise ValueError(f"project {p.name!r} is listed twice")
            seen.add(p.name)
        return self


def load_config(path: Path | None = None) -> Config:
    path = path or config_path()
    try:
        raw = tomllib.loads(path.read_text(encoding="utf-8"))
    except FileNotFoundError:
        raise SettingsError(f"{path} not found: start from {EXAMPLE}") from None
    except tomllib.TOMLDecodeError as e:
        raise SettingsError(f"{path}: not valid TOML: {e}") from None
    try:
        return Config.model_validate(raw)
    except ValidationError as e:
        raise SettingsError(f"{path}: {_explain(e)}") from None


def _explain(e: ValidationError) -> str:
    parts = []
    for err in e.errors():
        where = ".".join(str(x) for x in err["loc"]) or "file"
        msg = "unknown setting (a typo?)" if err["type"] == "extra_forbidden" else err["msg"]
        parts.append(f"{where}: {msg}")
    return "; ".join(parts)


# --- secrets.env ------------------------------------------------------------------------------

class Secrets(_Strict):
    jira_token: SecretStr
    jira_email: str | None = None  # Atlassian Cloud signs in with email and token


def load_secrets(path: Path | None = None) -> Secrets:
    """KEY=VALUE lines (`export`, quotes and # comments allowed). Refused unless only its owner can
    read it: a desktop-less WSL2 usually has no keyring, so the file's mode is the protection."""
    path = path or secrets_path()
    try:
        st = path.stat()
    except FileNotFoundError:
        raise SettingsError(f"{path} not found: write JIRA_TOKEN=... there, then chmod 600 it") from None
    if stat.S_IMODE(st.st_mode) & 0o077:
        raise SettingsError(f"{path} can be read by others: chmod 600 {path}")
    values: dict[str, str] = {}
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, _, value = line.removeprefix("export ").partition("=")
        value = value.strip()
        if len(value) >= 2 and value[0] == value[-1] and value[0] in "\"'":
            value = value[1:-1]
        values[key.strip()] = value
    if not values.get("JIRA_TOKEN"):
        raise SettingsError(f"{path} has no JIRA_TOKEN")
    return Secrets(jira_token=values["JIRA_TOKEN"], jira_email=values.get("JIRA_EMAIL") or None)
