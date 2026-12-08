"""The Coder: one LangGraph graph per Run, through the Gates (docs/plans/consolidation.md §4).

    start → identify ⇄ grill_session (at most 3 rounds) → plan ⇄ plan_approval
          → setup → implement → check ⇄ fix (at most 2 attempts) → commit → done

The two pauses for the operator, grill_session and plan_approval, are LangGraph interrupts. A UI
writes the answers or the decision to our tables; only the worker resumes the graph, and the node
reads them back from there. A reached limit ends in `blocked`; a rejected plan in `rejected`.

LangGraph re-runs an interrupted node from its first line on resume, and a node the worker was
running when it stopped. So each node's writes are guarded (written once) or idempotent, and
the Agent's work is split into nodes so a checkpoint follows each call.

Run states (queued, running, waiting) are the worker's; the nodes set the Gate, write questions,
plans and Attention Events, and set the final state.
"""
from __future__ import annotations

import sqlite3
import subprocess
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any, TypedDict

from langgraph.graph import END, START, StateGraph
from langgraph.types import Command, interrupt
from pydantic import BaseModel, ValidationError

from .. import agents, settings
from ..agents import Access, AgentError, Reply, Request
from ..agents.base import Runner
from ..state import db
from . import checks, prompts, worktree
from .prompts import MAX_FIX_ATTEMPTS, MAX_GRILL_ROUNDS

# Which Gate each node belongs to, as the runs table and the UI show it.
GATE_OF = {
    "start": "identification", "identify": "identification", "grill_session": "grill_session",
    "plan": "planning", "plan_approval": "plan_approval",
    "setup": "verification", "implement": "verification", "check": "verification", "fix": "verification",
    "commit": "verification",
}
PAUSES = ("grill_session", "plan_approval")


class RunState(TypedDict, total=False):
    run_id: int
    ticket: dict[str, Any]
    worktree: str
    base_sha: str
    summary: str  # what Identification found
    questions: list[str]  # Identification's open questions, for the next Grill Session round
    qa: list[dict[str, Any]]  # every answered question: round, question, answer
    rounds: int  # Grill Session rounds answered
    plan: str
    plan_version: int  # the version Planning wrote last; Plan Approval stores it once
    feedback: str  # the operator's, on the last plan
    checks: list[str]
    failure: str  # the last failed check
    fix_attempts: int
    reason: str  # why the Run is Blocked
    commit_sha: str


class SetupError(Exception):
    """The worktree cannot be checked: fix the setup (a registry, orchestrator.toml), then retry."""


Ask = Callable[[str, Request], Reply]  # (Gate's profile key, Request) → Reply


@dataclass
class Deps:
    """What the nodes use; tests replace `ask` and point `worktrees` at a temporary directory."""
    conn: sqlite3.Connection
    config: settings.Config
    mode: str
    worktrees: Path  # <state dir>/worktrees/<project>/<KEY>
    ask: Ask | None = None
    runner: Runner = field(default=subprocess.run)

    def __post_init__(self) -> None:
        if self.ask is None:
            self.ask = self._ask

    def _ask(self, profile_key: str, req: Request) -> Reply:
        profile, agent = agents.resolve(getattr(self.config.profiles, profile_key), self.mode)
        return agent.run(profile, req, runner=self.runner)

    def project(self, name: str) -> settings.Project:
        for p in self.config.projects:
            if p.name == name:
                return p
        raise AgentError(f"Active Project {name!r} is not in {settings.config_path()} any more")


def _structured(reply: Reply, model: type[BaseModel]) -> Any:
    try:
        return model.model_validate(reply.data or {})
    except ValidationError as e:
        raise AgentError(f"{reply.agent}'s answer does not fit the Gate: {e.errors()[0]['msg']}") from None


def build(deps: Deps, checkpointer: Any) -> Any:
    conn = deps.conn

    def gate(state: RunState, node: str) -> None:
        db.set_run(conn, state["run_id"], gate=GATE_OF[node])

    def ticket_key(state: RunState) -> str:
        return state["ticket"]["key"]

    # --- Identification and the Grill Session ---------------------------------------------

    def start(state: RunState) -> dict:
        run = db.get_run(conn, state["run_id"])
        t = dict(db.get_ticket(conn, run["ticket_key"]))
        db.set_run(conn, run["id"], gate="identification")
        p = deps.project(t["project"])
        path = deps.worktrees / p.name / t["key"]
        base = worktree.create(p.path, path, run["branch"], deps.runner)
        db.set_run(conn, run["id"], worktree=str(path))
        return {"ticket": t, "worktree": str(path), "base_sha": base, "qa": [], "rounds": 0, "fix_attempts": 0,
                "plan_version": 0, "feedback": "", "plan": ""}

    def identify(state: RunState) -> Command:
        gate(state, "identify")
        t, rounds, qa = state["ticket"], state.get("rounds", 0), state.get("qa", [])
        p = deps.project(t["project"])
        others = [o for o in deps.config.projects if o.name != p.name and o.path.is_dir()]
        prompt = prompts.identification(t, project=p.name, branch=f"agent/{t['key']}",
                                        others=[f"{o.name} ({o.path})" for o in others], qa=qa, rounds=rounds)
        reply = deps.ask("identification", Request(prompt, cwd=Path(state["worktree"]), access=Access.READ,
                                                   schema=prompts.schema(prompts.Identification),
                                                   extra_dirs=[o.path for o in others]))
        found = _structured(reply, prompts.Identification)
        questions = [q.strip() for q in found.questions if q.strip()]
        if not questions and rounds == 0 and t["ac_source"] in prompts.AC_QUESTION:
            questions = [prompts.AC_QUESTION[t["ac_source"]]]
        update = {"summary": found.summary, "questions": questions}
        if not questions:
            return Command(update=update, goto="plan")
        if rounds >= MAX_GRILL_ROUNDS:
            return Command(update={**update, "reason": f"the Grill Session reached {MAX_GRILL_ROUNDS} rounds and "
                                   f"Identification still has questions: {'; '.join(questions)}"}, goto="blocked")
        return Command(update=update, goto="grill_session")

    def grill_session(state: RunState) -> dict:
        gate(state, "grill_session")
        run_id, n = state["run_id"], state.get("rounds", 0) + 1
        if not db.questions(conn, run_id, round=n):
            with db.transaction(conn):
                db.add_questions(conn, run_id, round=n, questions=state["questions"])
                db.add_attention(conn, run_id, "grill_session",
                                 f"{ticket_key(state)}: {len(state['questions'])} question(s), "
                                 f"round {n} of {MAX_GRILL_ROUNDS}")
        interrupt({"run_id": run_id, "round": n})
        rows = db.questions(conn, run_id, round=n)
        qa = [*state.get("qa", []), *({"round": n, "question": r["text"], "answer": r["answer"] or ""} for r in rows)]
        db.set_run(conn, run_id, grill_rounds=n)
        return {"qa": qa, "rounds": n, "questions": []}

    # --- Planning and Plan Approval -------------------------------------------------------

    def plan(state: RunState) -> dict:
        gate(state, "plan")
        t = state["ticket"]
        prompt = prompts.planning(t, project=t["project"], summary=state.get("summary", ""), qa=state.get("qa", []),
                                  previous=state.get("plan", ""), feedback=state.get("feedback", ""))
        reply = deps.ask("planning", Request(prompt, cwd=Path(state["worktree"]), access=Access.READ,
                                             schema=prompts.schema(prompts.Planning)))
        last = db.latest_plan(conn, state["run_id"])
        return {"plan": _structured(reply, prompts.Planning).plan.strip(),
                "plan_version": (last["version"] if last else 0) + 1}

    def plan_approval(state: RunState) -> Command:
        gate(state, "plan_approval")
        run_id = state["run_id"]
        last = db.latest_plan(conn, run_id)
        if last is None or last["version"] < state["plan_version"]:  # not written yet on this pass
            with db.transaction(conn):
                db.add_plan(conn, run_id, state["plan"])
                last = db.latest_plan(conn, run_id)
                db.add_attention(conn, run_id, "plan_approval",
                                 f"{ticket_key(state)}: plan v{last['version']} to approve")
        interrupt({"run_id": run_id, "plan": last["version"]})
        last = db.latest_plan(conn, run_id)
        if last["decision"] == "approved":
            return Command(goto="setup")
        if last["decision"] == "changes":
            return Command(update={"feedback": last["feedback"] or ""}, goto="plan")
        return Command(update={"feedback": last["feedback"] or ""}, goto="rejected")

    # --- Verification ---------------------------------------------------------------------

    def setup(state: RunState) -> dict:
        gate(state, "setup")
        cwd = Path(state["worktree"])
        p = deps.project(state["ticket"]["project"])
        cmds = checks.verify_commands(p, cwd)
        if not cmds:
            raise SetupError(f"Active Project {p.name} has no verify commands: set `verify` in "
                             f"{settings.config_path()} or add lint, typecheck or test to package.json")
        result = checks.run(checks.setup_commands(p, cwd), cwd, deps.runner)
        if not result.ok:
            raise SetupError(f"setup {result.describe()}")
        return {"checks": cmds}

    def implement(state: RunState) -> dict:
        gate(state, "implement")
        prompt = prompts.implementation(state["ticket"], plan=state["plan"], checks=state["checks"])
        deps.ask("verification", Request(prompt, cwd=Path(state["worktree"]), access=Access.EDIT))
        return {}

    def check(state: RunState) -> Command:
        gate(state, "check")
        cwd = Path(state["worktree"])
        if not worktree.changes(cwd, deps.runner) and worktree.head(cwd, deps.runner) == state["base_sha"]:
            return Command(update={"reason": "the Agent changed nothing"}, goto="blocked")
        result = checks.run(state["checks"], cwd, deps.runner)
        if result.ok:
            return Command(update={"failure": ""}, goto="commit")
        if state.get("fix_attempts", 0) >= MAX_FIX_ATTEMPTS:
            return Command(update={"reason": f"Verification still fails after {MAX_FIX_ATTEMPTS} fix attempts: "
                                   f"{result.describe()}"}, goto="blocked")
        return Command(update={"failure": result.describe()}, goto="fix")

    def fix(state: RunState) -> dict:
        gate(state, "fix")
        n = state.get("fix_attempts", 0) + 1
        db.set_run(conn, state["run_id"], fix_attempts=n)
        prompt = prompts.fix(state["ticket"], plan=state["plan"], failure=state["failure"], attempt=n)
        deps.ask("verification", Request(prompt, cwd=Path(state["worktree"]), access=Access.EDIT))
        return {"fix_attempts": n}

    def commit(state: RunState) -> Command:
        gate(state, "commit")
        cwd = Path(state["worktree"])
        if worktree.head(cwd, deps.runner) != state["base_sha"]:
            return Command(update={"reason": "the Agent made commits itself; Umbra makes the only commit"},
                           goto="blocked")
        msg = prompts.commit_message(state["ticket"], plan_version=state["plan_version"], checks=state["checks"])
        try:
            sha = worktree.commit(cwd, msg, deps.runner)
        except worktree.GitError as e:
            return Command(update={"reason": f"the commit failed (a hook?): {e}"}, goto="blocked")
        return Command(update={"commit_sha": sha}, goto="done")

    # --- the ends -------------------------------------------------------------------------

    def done(state: RunState) -> dict:
        run_id, t, sha = state["run_id"], state["ticket"], state["commit_sha"]
        p = deps.project(t["project"])
        worktree.remove(p.path, Path(state["worktree"]), deps.runner)
        with db.transaction(conn):
            db.set_run(conn, run_id, state="done", commit_sha=sha, worktree=None)
            db.add_attention(conn, run_id, "done", f"{t['key']}: committed {sha[:10]} on agent/{t['key']} "
                                                   f"in {p.path}")
        return {}

    def blocked(state: RunState) -> dict:
        with db.transaction(conn):
            db.set_run(conn, state["run_id"], state="blocked", blocked_reason=state["reason"])
            db.add_attention(conn, state["run_id"], "blocked", f"{ticket_key(state)}: {state['reason']}")
        return {}

    def rejected(state: RunState) -> dict:
        t = state["ticket"]
        worktree.remove(deps.project(t["project"]).path, Path(state["worktree"]), deps.runner)
        db.set_run(conn, state["run_id"], state="cancelled", worktree=None,
                   blocked_reason=f"plan rejected: {state.get('feedback') or 'no comment'}")
        return {}

    g = StateGraph(RunState)
    for name, fn in [("start", start), ("identify", identify), ("grill_session", grill_session), ("plan", plan),
                     ("plan_approval", plan_approval), ("setup", setup), ("implement", implement),
                     ("check", check), ("fix", fix), ("commit", commit), ("done", done), ("blocked", blocked),
                     ("rejected", rejected)]:
        g.add_node(name, fn)
    g.add_edge(START, "start")
    g.add_edge("start", "identify")
    g.add_edge("grill_session", "identify")
    g.add_edge("plan", "plan_approval")
    g.add_edge("setup", "implement")
    g.add_edge("implement", "check")
    g.add_edge("fix", "check")
    for end in ("done", "blocked", "rejected"):
        g.add_edge(end, END)
    return g.compile(checkpointer=checkpointer)
