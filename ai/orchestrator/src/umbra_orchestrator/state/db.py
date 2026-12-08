"""Our tables in the Orchestrator's one SQLite file (ADR 0054).

They are the contract every front end reads (Streamlit now, the Go TUI later); LangGraph's
checkpoint tables share the file and are read only through the graph. The rules the code depends
on are in the schema itself, so a UI written in another language cannot break them:
- a Ticket has at most one active Run (queued, running or waiting);
- at most one Run is running, that is, executing Agent work;
- states, Gates, plan decisions and Attention Event kinds are closed lists.

A change to the schema is a new entry in MIGRATIONS and a new SCHEMA_VERSION; the Go side reads
the same schema_version table and refuses a version it does not know.
"""
from __future__ import annotations

import sqlite3
from collections.abc import Iterator
from contextlib import contextmanager
from datetime import UTC, datetime
from pathlib import Path

STATES = ("queued", "running", "waiting", "blocked", "done", "cancelled")
ACTIVE = ("queued", "running", "waiting")
GATES = ("identification", "grill_session", "planning", "plan_approval", "verification")
DECISIONS = ("approved", "rejected", "changes")
ATTENTION = ("grill_session", "plan_approval", "blocked", "ticket_changed", "done")
AC_SOURCES = ("field", "description", "none", "conflict")


def _in(values: tuple[str, ...]) -> str:
    return "(" + ", ".join(f"'{v}'" for v in values) + ")"


MIGRATIONS: list[str] = [
    # 1 · 2026-12-07 · M3.2
    f"""
    CREATE TABLE tickets (
        key                 TEXT PRIMARY KEY,           -- PROJ-123
        project             TEXT NOT NULL,              -- the Active Project it changes
        title               TEXT NOT NULL,
        description         TEXT NOT NULL DEFAULT '',
        acceptance_criteria TEXT NOT NULL DEFAULT '',
        ac_source           TEXT NOT NULL CHECK (ac_source IN {_in(AC_SOURCES)}),
        url                 TEXT NOT NULL,
        jira_updated        TEXT,                       -- JIRA's own timestamp, to notice edits
        claimed_at          TEXT NOT NULL,
        updated_at          TEXT NOT NULL
    );
    CREATE TABLE runs (
        id             INTEGER PRIMARY KEY,
        ticket_key     TEXT NOT NULL REFERENCES tickets(key),
        thread_id      TEXT UNIQUE,                     -- the LangGraph thread: one Run, one thread
        state          TEXT NOT NULL DEFAULT 'queued' CHECK (state IN {_in(STATES)}),
        gate           TEXT NOT NULL DEFAULT 'identification' CHECK (gate IN {_in(GATES)}),
        branch         TEXT NOT NULL,                   -- agent/<KEY>
        worktree       TEXT,
        grill_rounds   INTEGER NOT NULL DEFAULT 0 CHECK (grill_rounds >= 0),
        fix_attempts   INTEGER NOT NULL DEFAULT 0 CHECK (fix_attempts >= 0),
        blocked_reason TEXT,
        commit_sha     TEXT,
        flagged        TEXT,                            -- the Ticket changed in JIRA: shown, never acted on
        created_at     TEXT NOT NULL,
        updated_at     TEXT NOT NULL
    );
    CREATE UNIQUE INDEX one_active_run_per_ticket ON runs(ticket_key) WHERE state IN {_in(ACTIVE)};
    CREATE UNIQUE INDEX one_running_run ON runs(state) WHERE state = 'running';
    CREATE TABLE questions (                            -- a Grill Session: one round, several questions
        id          INTEGER PRIMARY KEY,
        run_id      INTEGER NOT NULL REFERENCES runs(id),
        round       INTEGER NOT NULL CHECK (round >= 1),
        position    INTEGER NOT NULL CHECK (position >= 1),
        text        TEXT NOT NULL,
        answer      TEXT,                               -- written by a UI
        answered_at TEXT,
        UNIQUE (run_id, round, position)
    );
    CREATE TABLE plans (
        id          INTEGER PRIMARY KEY,
        run_id      INTEGER NOT NULL REFERENCES runs(id),
        version     INTEGER NOT NULL CHECK (version >= 1),
        body        TEXT NOT NULL,
        decision    TEXT CHECK (decision IN {_in(DECISIONS)}),  -- written by a UI: Plan Approval
        feedback    TEXT,
        decided_at  TEXT,
        created_at  TEXT NOT NULL,
        UNIQUE (run_id, version)
    );
    CREATE TABLE attention_events (                     -- the inbox
        id          INTEGER PRIMARY KEY,
        run_id      INTEGER NOT NULL REFERENCES runs(id),
        kind        TEXT NOT NULL CHECK (kind IN {_in(ATTENTION)}),
        message     TEXT NOT NULL,
        created_at  TEXT NOT NULL,
        notified_at TEXT,                               -- toast or AnyType Task sent
        seen_at     TEXT                                -- the operator opened it
    );
    CREATE INDEX attention_unseen ON attention_events(seen_at, created_at);
    """,
]
SCHEMA_VERSION = len(MIGRATIONS)


class SchemaError(Exception):
    """The database cannot be used by this code."""


class StateError(Exception):
    """A write would break one of the rules above; the message names it."""


def now() -> str:
    return datetime.now(UTC).isoformat(timespec="seconds")


def _open(path: Path) -> sqlite3.Connection:
    conn = sqlite3.connect(path, check_same_thread=False, isolation_level=None)
    conn.row_factory = sqlite3.Row
    conn.execute("PRAGMA foreign_keys = ON")
    conn.execute("PRAGMA busy_timeout = 5000")
    return conn


def connect(path: Path) -> sqlite3.Connection:
    """Open (creating it if needed) and migrate. WAL, so a UI can read while the worker writes;
    a busy timeout, so two processes writing at once wait rather than fail; check_same_thread off,
    because LangGraph's SqliteSaver shares the connection under its own lock."""
    path.parent.mkdir(parents=True, exist_ok=True)
    conn = _open(path)
    conn.execute("PRAGMA journal_mode = WAL")
    migrate(conn)
    return conn


def open_existing(path: Path) -> sqlite3.Connection:
    """For front ends: never creates or migrates; the database must be at this code's version."""
    if not path.exists():
        raise SchemaError(f"{path} does not exist yet: the first Run creates it")
    conn = _open(path)
    v = version(conn)
    if v != SCHEMA_VERSION:
        conn.close()
        raise SchemaError(f"{path} is at schema version {v}, this code reads {SCHEMA_VERSION}: "
                          f"update this checkout or start the worker once")
    return conn


def version(conn: sqlite3.Connection) -> int:
    row = conn.execute("SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'schema_version'").fetchone()
    if row is None:
        return 0
    return conn.execute("SELECT version FROM schema_version").fetchone()[0]


def migrate(conn: sqlite3.Connection) -> None:
    current = version(conn)
    if current > SCHEMA_VERSION:
        raise SchemaError(f"the database is at schema version {current}, written by a newer Orchestrator "
                          f"than this one ({SCHEMA_VERSION}); update this checkout")
    if current == SCHEMA_VERSION:
        return
    conn.execute("BEGIN IMMEDIATE")
    try:
        if current == 0:
            conn.execute("CREATE TABLE schema_version (version INTEGER NOT NULL)")
            conn.execute("INSERT INTO schema_version VALUES (0)")
        for v in range(current, SCHEMA_VERSION):
            for stmt in MIGRATIONS[v].split(";"):
                if stmt.strip():
                    conn.execute(stmt)
            conn.execute("UPDATE schema_version SET version = ?", (v + 1,))
        conn.execute("COMMIT")
    except BaseException:
        conn.execute("ROLLBACK")
        raise


@contextmanager
def transaction(conn: sqlite3.Connection) -> Iterator[None]:
    """Several writes as one: a crash leaves all of them or none."""
    conn.execute("BEGIN IMMEDIATE")
    try:
        yield
    except BaseException:
        conn.execute("ROLLBACK")
        raise
    conn.execute("COMMIT")


def _write(conn: sqlite3.Connection, sql: str, args: tuple, rule: str) -> sqlite3.Cursor:
    try:
        return conn.execute(sql, args)
    except sqlite3.IntegrityError as e:
        msg = str(e)
        if "one_active_run_per_ticket" in msg or "runs.ticket_key" in msg and "UNIQUE" in msg:
            raise StateError(f"{rule}: the Ticket already has an active Run") from None
        if "one_running_run" in msg or "runs.state" in msg and "UNIQUE" in msg:
            raise StateError(f"{rule}: another Run is executing Agent work") from None
        raise StateError(f"{rule}: {msg}") from None


# --- Tickets ----------------------------------------------------------------------------------

def upsert_ticket(conn, *, key: str, project: str, title: str, description: str, acceptance_criteria: str,
                  ac_source: str, url: str, jira_updated: str | None = None) -> None:
    t = now()
    _write(conn, """
        INSERT INTO tickets (key, project, title, description, acceptance_criteria, ac_source, url, jira_updated,
                             claimed_at, updated_at)
        VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
        ON CONFLICT (key) DO UPDATE SET project = excluded.project, title = excluded.title,
            description = excluded.description, acceptance_criteria = excluded.acceptance_criteria,
            ac_source = excluded.ac_source, url = excluded.url, jira_updated = excluded.jira_updated,
            updated_at = excluded.updated_at""",
           (key, project, title, description, acceptance_criteria, ac_source, url, jira_updated, t, t), "Ticket")


# --- Runs -------------------------------------------------------------------------------------

RUN_FIELDS = {"state", "gate", "worktree", "grill_rounds", "fix_attempts", "blocked_reason", "commit_sha", "flagged"}


def create_run(conn, ticket_key: str) -> int:
    t = now()
    cur = _write(conn, "INSERT INTO runs (ticket_key, branch, created_at, updated_at) VALUES (?, ?, ?, ?)",
                 (ticket_key, f"agent/{ticket_key}", t, t), "new Run")
    run_id = cur.lastrowid
    conn.execute("UPDATE runs SET thread_id = ? WHERE id = ?", (f"{ticket_key}/{run_id}", run_id))
    return run_id


def get_run(conn, run_id: int) -> sqlite3.Row:
    row = conn.execute("SELECT * FROM runs WHERE id = ?", (run_id,)).fetchone()
    if row is None:
        raise StateError(f"no Run {run_id}")
    return row


def set_run(conn, run_id: int, **fields) -> None:
    unknown = set(fields) - RUN_FIELDS
    if unknown:
        raise StateError(f"Run fields that cannot be set: {', '.join(sorted(unknown))}")
    if not fields:
        return
    cols = ", ".join(f"{k} = ?" for k in fields)
    _write(conn, f"UPDATE runs SET {cols}, updated_at = ? WHERE id = ?", (*fields.values(), now(), run_id),
           f"Run {run_id}")


def transition(conn, run_id: int, from_states: tuple[str, ...], to: str, **fields) -> bool:
    """Move a Run only if it is still in one of from_states: the worker and the Scout both move
    Runs, and neither may undo the other's move. False when the Run had moved on."""
    unknown = set(fields) - RUN_FIELDS
    if unknown:
        raise StateError(f"Run fields that cannot be set: {', '.join(sorted(unknown))}")
    sets = "".join(f", {k} = ?" for k in fields)
    marks = ", ".join("?" for _ in from_states)
    cur = _write(conn, f"UPDATE runs SET state = ?{sets}, updated_at = ? WHERE id = ? AND state IN ({marks})",
                 (to, *fields.values(), now(), run_id, *from_states), f"Run {run_id}")
    return cur.rowcount == 1


# --- the Grill Session ------------------------------------------------------------------------

def add_questions(conn, run_id: int, *, round: int, questions: list[str]) -> list[int]:
    ids = []
    for i, q in enumerate(questions, 1):
        cur = _write(conn, "INSERT INTO questions (run_id, round, position, text) VALUES (?, ?, ?, ?)",
                     (run_id, round, i, q), "Grill Session")
        ids.append(cur.lastrowid)
    return ids


def questions(conn, run_id: int, *, round: int) -> list[sqlite3.Row]:
    return conn.execute("SELECT * FROM questions WHERE run_id = ? AND round = ? ORDER BY position",
                        (run_id, round)).fetchall()


def answer(conn, question_id: int, text: str) -> None:
    _write(conn, "UPDATE questions SET answer = ?, answered_at = ? WHERE id = ?", (text, now(), question_id),
           "answer")


def round_answered(conn, run_id: int, round: int) -> bool:
    row = conn.execute("SELECT count(*), count(answer) FROM questions WHERE run_id = ? AND round = ?",
                       (run_id, round)).fetchone()
    return row[0] > 0 and row[0] == row[1]


# --- plans and Plan Approval ------------------------------------------------------------------

def add_plan(conn, run_id: int, body: str) -> int:
    v = conn.execute("SELECT coalesce(max(version), 0) + 1 FROM plans WHERE run_id = ?", (run_id,)).fetchone()[0]
    return _write(conn, "INSERT INTO plans (run_id, version, body, created_at) VALUES (?, ?, ?, ?)",
                  (run_id, v, body, now()), "plan").lastrowid


def latest_plan(conn, run_id: int) -> sqlite3.Row | None:
    return conn.execute("SELECT * FROM plans WHERE run_id = ? ORDER BY version DESC LIMIT 1", (run_id,)).fetchone()


def decide_plan(conn, plan_id: int, decision: str, feedback: str | None = None) -> None:
    cur = _write(conn, "UPDATE plans SET decision = ?, feedback = ?, decided_at = ? WHERE id = ? AND decision IS NULL",
                 (decision, feedback, now(), plan_id), "Plan Approval")
    if cur.rowcount == 0:
        raise StateError(f"plan {plan_id} is already decided (or does not exist)")


# --- Attention Events -------------------------------------------------------------------------

def add_attention(conn, run_id: int, kind: str, message: str) -> int:
    return _write(conn, "INSERT INTO attention_events (run_id, kind, message, created_at) VALUES (?, ?, ?, ?)",
                  (run_id, kind, message, now()), "Attention Event").lastrowid


def inbox(conn) -> list[sqlite3.Row]:
    return conn.execute("SELECT * FROM attention_events WHERE seen_at IS NULL ORDER BY created_at, id").fetchall()


def mark_seen(conn, event_id: int) -> None:
    conn.execute("UPDATE attention_events SET seen_at = ? WHERE id = ?", (now(), event_id))


# --- reads for the worker and the CLI ---------------------------------------------------------

def get_ticket(conn, key: str) -> sqlite3.Row:
    row = conn.execute("SELECT * FROM tickets WHERE key = ?", (key,)).fetchone()
    if row is None:
        raise StateError(f"no Ticket {key}")
    return row


def runs(conn, states: tuple[str, ...] | None = None) -> list[sqlite3.Row]:
    """Oldest first: the order the worker takes them in."""
    if states is None:
        return conn.execute("SELECT * FROM runs ORDER BY id").fetchall()
    marks = ", ".join("?" for _ in states)
    return conn.execute(f"SELECT * FROM runs WHERE state IN ({marks}) ORDER BY id", states).fetchall()
