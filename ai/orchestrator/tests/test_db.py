import sqlite3

import pytest

from umbra_orchestrator.state import db


@pytest.fixture
def conn(tmp_path):
    c = db.connect(tmp_path / "o.sqlite3")
    yield c
    c.close()


def ticket(conn, key="PROJ-1"):
    db.upsert_ticket(conn, key=key, project="checkout", title="Cart total", description="…",
                     acceptance_criteria="- totals add up", ac_source="field", url=f"https://j/browse/{key}")


def test_wal_foreign_keys_and_the_version(conn, tmp_path):
    assert conn.execute("PRAGMA journal_mode").fetchone()[0] == "wal"
    assert conn.execute("PRAGMA foreign_keys").fetchone()[0] == 1
    assert db.version(conn) == db.SCHEMA_VERSION


def test_connecting_again_keeps_the_data(tmp_path):
    p = tmp_path / "o.sqlite3"
    c = db.connect(p)
    ticket(c)
    c.close()
    c = db.connect(p)
    assert c.execute("SELECT title FROM tickets WHERE key = 'PROJ-1'").fetchone()[0] == "Cart total"


def test_a_database_from_a_newer_orchestrator_is_refused(tmp_path):
    p = tmp_path / "o.sqlite3"
    db.connect(p).close()
    raw = sqlite3.connect(p)
    raw.execute("UPDATE schema_version SET version = ?", (db.SCHEMA_VERSION + 1,))
    raw.commit()
    raw.close()
    with pytest.raises(db.SchemaError, match="newer"):
        db.connect(p)


def test_a_run_is_one_langgraph_thread_on_its_own_branch(conn):
    ticket(conn)
    run = db.create_run(conn, "PROJ-1")
    row = db.get_run(conn, run)
    assert row["state"] == "queued" and row["gate"] == "identification"
    assert row["thread_id"] == f"PROJ-1/{run}" and row["branch"] == "agent/PROJ-1"


def test_a_ticket_has_at_most_one_active_run(conn):
    ticket(conn)
    first = db.create_run(conn, "PROJ-1")
    with pytest.raises(db.StateError, match="already has an active Run"):
        db.create_run(conn, "PROJ-1")
    db.set_run(conn, first, state="blocked", blocked_reason="3 Grill Sessions without enough context")
    db.create_run(conn, "PROJ-1")  # a Blocked Run no longer holds the Ticket


def test_only_one_run_executes_agent_work_at_a_time(conn):
    ticket(conn, "PROJ-1")
    ticket(conn, "PROJ-2")
    a, b = db.create_run(conn, "PROJ-1"), db.create_run(conn, "PROJ-2")
    db.set_run(conn, a, state="running")
    with pytest.raises(db.StateError, match="another Run is executing"):
        db.set_run(conn, b, state="running")
    db.set_run(conn, a, state="waiting", gate="grill_session")  # waiting for the operator frees the place
    db.set_run(conn, b, state="running")


def test_states_and_gates_are_checked(conn):
    ticket(conn)
    r = db.create_run(conn, "PROJ-1")
    with pytest.raises(db.StateError):
        db.set_run(conn, r, state="sleeping")
    with pytest.raises(db.StateError):
        db.set_run(conn, r, gate="review")
    with pytest.raises(db.StateError):
        db.set_run(conn, r, color="blue")


def test_grill_questions_and_the_operators_answers(conn):
    ticket(conn)
    r = db.create_run(conn, "PROJ-1")
    qs = db.add_questions(conn, r, round=1, questions=["Which API version?", "Is the old cart kept?"])
    assert [q["position"] for q in db.questions(conn, r, round=1)] == [1, 2]
    assert not db.round_answered(conn, r, 1)
    db.answer(conn, qs[0], "v2")
    db.answer(conn, qs[1], "no")
    assert db.round_answered(conn, r, 1)
    assert [q["answer"] for q in db.questions(conn, r, round=1)] == ["v2", "no"]


def test_plans_are_versioned_and_decided_once(conn):
    ticket(conn)
    r = db.create_run(conn, "PROJ-1")
    p1 = db.add_plan(conn, r, "1. change the total")
    db.decide_plan(conn, p1, "changes", feedback="also round to cents")
    p2 = db.add_plan(conn, r, "1. change the total\n2. round")
    assert db.latest_plan(conn, r)["id"] == p2 and db.latest_plan(conn, r)["version"] == 2
    db.decide_plan(conn, p2, "approved")
    with pytest.raises(db.StateError, match="already decided"):
        db.decide_plan(conn, p2, "rejected")
    with pytest.raises(db.StateError):
        db.decide_plan(conn, p1, "maybe")


def test_attention_events_are_the_inbox(conn):
    ticket(conn)
    r = db.create_run(conn, "PROJ-1")
    e = db.add_attention(conn, r, "grill_session", "PROJ-1 needs 2 answers")
    db.add_attention(conn, r, "plan_approval", "PROJ-1 has a plan to approve")
    assert [x["kind"] for x in db.inbox(conn)] == ["grill_session", "plan_approval"]
    db.mark_seen(conn, e)
    assert [x["kind"] for x in db.inbox(conn)] == ["plan_approval"]
    with pytest.raises(db.StateError):
        db.add_attention(conn, r, "party", "x")


def test_langgraphs_checkpoint_tables_share_the_file(tmp_path):
    from langgraph.checkpoint.sqlite import SqliteSaver

    p = tmp_path / "o.sqlite3"
    c = db.connect(p)
    saver = SqliteSaver(c)
    saver.setup()
    names = {r[0] for r in c.execute("SELECT name FROM sqlite_master WHERE type = 'table'")}
    assert {"tickets", "runs", "checkpoints", "writes"} <= names
    c.close()
    assert db.version(db.connect(p)) == db.SCHEMA_VERSION  # our migration ignores their tables
