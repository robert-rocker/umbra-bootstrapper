"""Profiles and the Mode: which Agent, with which settings, may run here (ADR 0053, 0007)."""
from __future__ import annotations

import tomllib
from pathlib import Path

from .. import settings
from .base import Agent, AgentError, Profile
from .claude import Claude
from .copilot import Copilot
from .gemini import Gemini

AI_ROOT = Path(__file__).resolve().parents[4]  # ai/: the AI-Standard's profiles/ and routing/
ADAPTERS: dict[str, Agent] = {"claude": Claude(), "copilot": Copilot(), "agy": Gemini()}


def load_profiles() -> dict[str, Profile]:
    """The user's copy (`um ai` writes ~/.config/umbra/profiles.toml), else the AI-Standard's."""
    user = settings.config_dir() / "profiles.toml"
    src = user if user.exists() else AI_ROOT / "profiles" / "profiles.toml"
    raw = tomllib.loads(src.read_text(encoding="utf-8"))
    return {n: Profile(name=n, **v) for n, v in raw.get("profile", {}).items()}


def allowed_agents(mode: str) -> set[str]:
    """Work Mode: the agents of routing/rules.toml's [modes.work] (company Claude and Copilot)."""
    if mode == "work":
        rules = tomllib.loads((AI_ROOT / "routing" / "rules.toml").read_text(encoding="utf-8"))
        return set(rules["modes"]["work"]["agents"])
    return set(ADAPTERS)


def resolve(profile_name: str, mode: str) -> tuple[Profile, Agent]:
    profiles = load_profiles()
    if profile_name not in profiles:
        raise AgentError(f"no Profile {profile_name!r}; see `um ai profile ls`")
    p = profiles[profile_name]
    if p.agent not in ADAPTERS:
        raise AgentError(f"Profile {profile_name}: no adapter for Agent {p.agent!r}")
    if p.agent not in allowed_agents(mode):
        raise AgentError(f"Profile {profile_name} uses {p.agent}, which is not allowed in {mode} Mode (ADR 0007)")
    return p, ADAPTERS[p.agent]
