"""What any front end may read and write: the Streamlit app now, the Go TUI later (ADR 0054).

A front end writes only the operator's answers: Grill Session answers, Plan Approval decisions,
and when an Attention Event was seen. It never resumes a Run; the worker notices the answer.
`connect` enforces this with an SQLite authorizer, so a bug here cannot move a Run.
"""
from __future__ import annotations

import sqlite3
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from .. import settings
from ..state import db

# (table, column) a front end may UPDATE; nothing may be inserted or deleted.
WRITABLE = {
    ("questions", "answer"), ("questions", "answered_at"),
    ("plans", "decision"), ("plans", "feedback"), ("plans", "decided_at"),
    ("attention_events", "seen_at"),
}
_ALLOWED = {sqlite3.SQLITE_READ, sqlite3.SQLITE_SELECT, sqlite3.SQLITE_FUNCTION, sqlite3.SQLITE_PRAGMA,
            sqlite3.SQLITE_TRANSACTION, sqlite3.SQLITE_RECURSIVE}


class UIError(Exception):
    """The operator's input cannot be taken as it is; the message says why."""


def _authorize(action: int, arg1: str | None, arg2: str | None, _db: str | None, _src: str | None) -> int:
    if action in _ALLOWED:
        return sqlite3.SQLITE_OK
    if action == sqlite3.SQLITE_UPDATE and (arg1, arg2) in WRITABLE:
        return sqlite3.SQLITE_OK
    return sqlite3.SQLITE_DENY


def connect(path: Path | None = None) -> sqlite3.Connection:
    conn = db.open_existing(path or settings.db_path())
    conn.set_authorizer(_authorize)
    return conn


# --- reads ------------------------------------------------------------------------------------

def needs_you(conn: sqlite3.Connection) -> list[sqlite3.Row]:
    """Runs paused for the operator, oldest first; they stay here until answered."""
    return conn.execute("""
        SELECT runs.*, tickets.title FROM runs JOIN tickets ON tickets.key = runs.ticket_key
        WHERE runs.state = 'waiting' ORDER BY runs.updated_at, runs.id""").fetchall()


def inbox(conn: sqlite3.Connection, include_seen: bool = False) -> list[sqlite3.Row]:
    where = "" if include_seen else "WHERE e.seen_at IS NULL"
    return conn.execute(f"""
        SELECT e.*, runs.ticket_key FROM attention_events e JOIN runs ON runs.id = e.run_id
        {where} ORDER BY e.created_at DESC, e.id DESC LIMIT 200""").fetchall()


def all_runs(conn: sqlite3.Connection) -> list[sqlite3.Row]:
    return conn.execute("""
        SELECT runs.*, tickets.title FROM runs JOIN tickets ON tickets.key = runs.ticket_key
        ORDER BY runs.id DESC""").fetchall()


@dataclass
class RunView:
    run: sqlite3.Row
    ticket: sqlite3.Row
    rounds: dict[int, list[sqlite3.Row]] = field(default_factory=dict)
    plans: list[sqlite3.Row] = field(default_factory=list)  # newest first
    events: list[sqlite3.Row] = field(default_factory=list)

    @property
    def asks_answers(self) -> bool:
        return self.run["state"] == "waiting" and self.run["gate"] == "grill_session"

    @property
    def asks_decision(self) -> bool:
        return (self.run["state"] == "waiting" and self.run["gate"] == "plan_approval" and bool(self.plans)
                and self.plans[0]["decision"] is None)

    @property
    def open_round(self) -> int:
        return self.run["grill_rounds"] + 1


def run_view(conn: sqlite3.Connection, run_id: int) -> RunView:
    run = db.get_run(conn, run_id)
    v = RunView(run, db.get_ticket(conn, run["ticket_key"]))
    for q in conn.execute("SELECT * FROM questions WHERE run_id = ? ORDER BY round, position", (run_id,)):
        v.rounds.setdefault(q["round"], []).append(q)
    v.plans = conn.execute("SELECT * FROM plans WHERE run_id = ? ORDER BY version DESC", (run_id,)).fetchall()
    v.events = conn.execute("SELECT * FROM attention_events WHERE run_id = ? ORDER BY id DESC", (run_id,)).fetchall()
    return v


# --- the operator's writes --------------------------------------------------------------------

def _waiting_at(conn: sqlite3.Connection, run_id: int, gate: str) -> sqlite3.Row:
    run = db.get_run(conn, run_id)
    if run["state"] != "waiting" or run["gate"] != gate:
        raise UIError(f"Run {run_id} is {run['state']} at {run['gate']}, no longer waiting for this: reload")
    return run


def submit_answers(conn: sqlite3.Connection, run_id: int, round: int, answers: dict[int, str]) -> None:
    """Every question of the open round, answered at once."""
    run = _waiting_at(conn, run_id, "grill_session")
    if round != run["grill_rounds"] + 1:
        raise UIError(f"round {round} is not the open one ({run['grill_rounds'] + 1}): reload")
    qs = {q["id"]: q for q in db.questions(conn, run_id, round=round)}
    if set(answers) != set(qs):
        raise UIError("the answers do not match this round's questions: reload")
    empty = [qs[i]["position"] for i, a in answers.items() if not a.strip()]
    if empty:
        raise UIError(f"answer every question (missing: {', '.join(map(str, sorted(empty)))})")
    with db.transaction(conn):
        for i, a in answers.items():
            db.answer(conn, i, a.strip())


DECISIONS = {"approve": "approved", "changes": "changes", "reject": "rejected"}


def submit_decision(conn: sqlite3.Connection, run_id: int, plan_id: int, decision: str | None,
                    feedback: str = "") -> None:
    """Plan Approval. Asking for changes needs a comment; so the Agent knows what to change."""
    _waiting_at(conn, run_id, "plan_approval")
    latest = db.latest_plan(conn, run_id)
    if latest is None or latest["id"] != plan_id:
        raise UIError("a newer plan is waiting: reload")
    if decision is None:
        raise UIError("choose a decision")
    if decision not in DECISIONS:
        raise UIError(f"unknown decision {decision!r}")
    if decision == "changes" and not feedback.strip():
        raise UIError("say what to change")
    try:
        db.decide_plan(conn, plan_id, DECISIONS[decision], feedback.strip() or None)
    except db.StateError as e:
        raise UIError(str(e)) from None


def mark_seen(conn: sqlite3.Connection, run_id: int) -> None:
    conn.execute("UPDATE attention_events SET seen_at = ? WHERE run_id = ? AND seen_at IS NULL", (db.now(), run_id))


def describe(run: Any) -> str:
    """One line for a Run in a list."""
    state = {"waiting": {"grill_session": "questions to answer", "plan_approval": "plan to approve"}
             .get(run["gate"], "waiting")}.get(run["state"], run["state"])
    return f"{run['ticket_key']} · {state}"
