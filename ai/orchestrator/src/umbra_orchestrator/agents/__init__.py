"""The Agent Adapter: one interface over the headless Agent CLIs (ADR 0053).

    profile, agent = resolve("deep", mode)
    reply = agent.run(profile, Request(prompt, cwd=worktree, access=Access.READ, schema=...))
"""
from .base import Access, Agent, AgentError, Profile, Reply, Request
from .profiles import ADAPTERS, allowed_agents, load_profiles, resolve

__all__ = ["ADAPTERS", "Access", "Agent", "AgentError", "Profile", "Reply", "Request", "allowed_agents",
           "load_profiles", "resolve"]
