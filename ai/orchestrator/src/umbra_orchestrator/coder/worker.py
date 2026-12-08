"""The worker: the only process that runs or resumes a Run's graph (ADR 0054).

One Run executes Agent work at a time; Runs waiting for the operator do not block the queue. Each
step takes, in order:
1. a waiting Run whose operator has answered (all of a Grill Session round, or a plan decision);
2. the oldest queued Run: new, retried, or left running when the worker last stopped.

A node that raises (an Agent or git failure) leaves the graph where it was and Blocks the Run with
the error; `retry` queues it again and the graph continues from that node. A Run Blocked by a
limit has finished its graph and cannot be retried.
"""
from __future__ import annotations

import logging
import sqlite3
import time
from pathlib import Path
from typing import Any

from langgraph.checkpoint.sqlite import SqliteSaver
from langgraph.types import Command

from .. import lock, notify, settings
from ..state import db
from . import graph as coder

log = logging.getLogger("umbra.worker")


WorkerBusy = lock.Busy


class Worker:
    def __init__(self, deps: coder.Deps, db_path: Path):
        self.deps, self.conn = deps, deps.conn
        self._saver_conn = sqlite3.connect(db_path, check_same_thread=False)
        self.saver = SqliteSaver(self._saver_conn)
        self.saver.setup()
        self.graph = coder.build(deps, self.saver)
        self._lock_file: Any = None

    # --- one worker per database -----------------------------------------------------------

    def lock(self, path: Path) -> None:
        self._lock_file = lock.acquire(path, "worker")

    def close(self) -> None:
        self._saver_conn.close()
        self.conn.close()
        if self._lock_file:
            self._lock_file.close()

    # --- the queue -------------------------------------------------------------------------

    def recover(self) -> list[int]:
        """Runs left `running` by a worker that stopped mid-node go back to the queue."""
        ids = [r["id"] for r in db.runs(self.conn, ("running",))]
        for i in ids:
            db.set_run(self.conn, i, state="queued")
        return ids

    def config(self, run: sqlite3.Row) -> dict:
        return {"configurable": {"thread_id": run["thread_id"]}}

    def answered(self, run: sqlite3.Row) -> bool:
        if run["gate"] == "grill_session":
            return db.round_answered(self.conn, run["id"], run["grill_rounds"] + 1)
        if run["gate"] == "plan_approval":
            p = db.latest_plan(self.conn, run["id"])
            return p is not None and p["decision"] is not None
        return False

    def next_run(self) -> tuple[sqlite3.Row, Any] | None:
        for run in db.runs(self.conn, ("waiting",)):
            if self.answered(run):
                return run, Command(resume={"run_id": run["id"]})
        for run in db.runs(self.conn, ("queued",)):
            started = self.graph.get_state(self.config(run)).values
            return run, (None if started else {"run_id": run["id"]})
        return None

    def step(self) -> int | None:
        """Run one Run until it pauses or ends; its id, or None when there was nothing to do."""
        job = self.next_run()
        if job is None:
            return None
        run, graph_input = job
        cfg = self.config(run)
        if not db.transition(self.conn, run["id"], (run["state"],), "running"):
            return run["id"]  # the Scout cancelled it a moment ago
        log.info("run %s (%s): %s", run["id"], run["ticket_key"], "resume" if graph_input is not None
                 and isinstance(graph_input, Command) else "start")
        try:
            self.graph.invoke(graph_input, cfg, durability="sync")
        except Exception as e:  # an Agent, git or check failure: Blocked, and retryable
            gate = db.get_run(self.conn, run["id"])["gate"]
            reason = f"{gate} failed: {e}"
            log.warning("run %s: %s", run["id"], reason)
            with db.transaction(self.conn):
                db.set_run(self.conn, run["id"], state="blocked", blocked_reason=reason)
                db.add_attention(self.conn, run["id"], "blocked",
                                 f"{run['ticket_key']}: {reason} (umbra-orchestrator retry {run['id']})")
            return run["id"]
        snap = self.graph.get_state(cfg)
        if snap.next:  # paused at a Grill Session or Plan Approval
            db.set_run(self.conn, run["id"], state="waiting", gate=coder.GATE_OF[snap.next[0]])
        elif db.get_run(self.conn, run["id"])["state"] == "running":  # cannot happen: every end sets a state
            db.set_run(self.conn, run["id"], state="blocked", blocked_reason="the graph ended without an outcome")
        return run["id"]

    def retry(self, run_id: int) -> None:
        """Queue a Run Blocked by an error again; it continues from the node that failed."""
        run = db.get_run(self.conn, run_id)
        if run["state"] != "blocked":
            raise db.StateError(f"Run {run_id} is {run['state']}, not blocked")
        if not self.graph.get_state(self.config(run)).next:
            raise db.StateError(f"Run {run_id} was Blocked by a limit, not an error: it cannot be retried "
                                f"({run['blocked_reason']})")
        db.set_run(self.conn, run_id, state="queued", blocked_reason=None)

    def forever(self, interval_s: float = 5.0) -> None:
        for i in self.recover():
            log.info("run %s was left running: queued again", i)
        while True:
            busy = self.step() is not None
            notify.flush(self.conn, self.deps.mode)
            if not busy:
                time.sleep(interval_s)


def enqueue(conn: sqlite3.Connection, *, key: str, project: str, title: str, url: str, description: str = "",
            acceptance_criteria: str = "", ac_source: str | None = None) -> int:
    """A Ticket and its queued Run, as the Scout will write them after a Claim (M3.5)."""
    source = ac_source or ("field" if acceptance_criteria.strip() else "none")
    with db.transaction(conn):
        db.upsert_ticket(conn, key=key, project=project, title=title, description=description,
                         acceptance_criteria=acceptance_criteria, ac_source=source, url=url)
        return db.create_run(conn, key)


def open_worker(mode: str | None = None, db_path: Path | None = None) -> Worker:
    """The worker for this environment: its Mode, orchestrator.toml and database."""
    mode = mode or settings.read_mode()
    path = db_path or settings.db_path()
    deps = coder.Deps(conn=db.connect(path), config=settings.load_config(), mode=mode,
                      worktrees=settings.state_dir() / "worktrees")
    return Worker(deps, path)
