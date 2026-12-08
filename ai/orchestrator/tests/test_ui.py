"""The operator's side: ui/actions.py's rules, and the Streamlit app driven by AppTest, with the worker."""
import sqlite3
from pathlib import Path

import pytest
from conftest import Agents

from umbra_orchestrator import settings
from umbra_orchestrator.coder.worker import enqueue
from umbra_orchestrator.state import db
from umbra_orchestrator.ui import actions

AppTest = pytest.importorskip("streamlit.testing.v1").AppTest
APP = str(Path(actions.__file__).with_name("app.py"))


@pytest.fixture
def worker(make):
    """A worker over the environment's own database, the one the UI opens."""
    return lambda agents=None, **kw: make(agents=agents, path=settings.db_path(), **kw)


def queue(w, key="PROJ-1", ac="The page shows the total."):
    return enqueue(w.conn, key=key, project="web", title="Show the total", url=f"https://jira.example.com/{key}",
                   description="Customers want the total.", acceptance_criteria=ac)


def grilled(worker, questions=("Which endpoint?", "Mobile too?")):
    agents = Agents()
    agents.identify = [{"summary": "s", "questions": list(questions)}]
    w = worker(agents)
    i = queue(w)
    w.step()
    return w, i


def app(run_id=None):
    at = AppTest.from_file(APP, default_timeout=30)
    if run_id is not None:
        at.query_params["run"] = str(run_id)
    return at.run()


# --- actions: what a front end may write ------------------------------------------------------

def test_a_front_end_cannot_create_the_database(env):
    with pytest.raises(db.SchemaError, match="first Run creates it"):
        actions.connect()
    assert not settings.db_path().exists()


def test_a_front_end_writes_only_answers(worker):
    w, i = grilled(worker)
    ui = actions.connect()
    for sql in ("UPDATE runs SET state = 'done'", "UPDATE tickets SET title = 'x'", "DELETE FROM questions",
                "INSERT INTO attention_events (run_id, kind, message, created_at) VALUES (1, 'done', 'x', 'now')",
                "UPDATE questions SET text = 'x'", "DROP TABLE plans", "UPDATE plans SET body = 'x'"):
        with pytest.raises(sqlite3.DatabaseError, match="not authorized"):
            ui.execute(sql)
    q = db.questions(ui, i, round=1)[0]
    db.answer(ui, q["id"], "allowed")  # the one kind of write a UI makes
    assert db.questions(w.conn, i, round=1)[0]["answer"] == "allowed"


def test_answers_must_cover_the_open_round(worker):
    w, i = grilled(worker)
    ui = actions.connect()
    q1, q2 = db.questions(ui, i, round=1)
    with pytest.raises(actions.UIError, match="missing: 2"):
        actions.submit_answers(ui, i, 1, {q1["id"]: "/api/total", q2["id"]: "  "})
    with pytest.raises(actions.UIError, match="do not match"):
        actions.submit_answers(ui, i, 1, {q1["id"]: "/api/total"})
    with pytest.raises(actions.UIError, match="not the open one"):
        actions.submit_answers(ui, i, 2, {q1["id"]: "a", q2["id"]: "b"})
    assert not db.round_answered(ui, i, 1)  # nothing half-written
    actions.submit_answers(ui, i, 1, {q1["id"]: " /api/total ", q2["id"]: "No."})
    assert [q["answer"] for q in db.questions(ui, i, round=1)] == ["/api/total", "No."]


def test_a_decision_needs_the_latest_plan_and_a_reason_for_changes(worker):
    w = worker()
    i = queue(w)
    w.step()
    ui = actions.connect()
    plan = db.latest_plan(ui, i)
    with pytest.raises(actions.UIError, match="say what to change"):
        actions.submit_decision(ui, i, plan["id"], "changes", " ")
    with pytest.raises(actions.UIError, match="newer plan"):
        actions.submit_decision(ui, i, plan["id"] + 1, "approve")
    with pytest.raises(actions.UIError, match="unknown decision"):
        actions.submit_decision(ui, i, plan["id"], "maybe")
    with pytest.raises(actions.UIError, match="choose a decision"):
        actions.submit_decision(ui, i, plan["id"], None)
    actions.submit_decision(ui, i, plan["id"], "approve")
    assert db.latest_plan(ui, i)["decision"] == "approved"


def test_a_form_for_a_run_the_worker_took_is_refused(worker):
    w, i = grilled(worker)
    ui = actions.connect()
    db.set_run(w.conn, i, state="running")  # the worker moved on
    qs = db.questions(ui, i, round=1)
    with pytest.raises(actions.UIError, match="no longer waiting"):
        actions.submit_answers(ui, i, 1, {q["id"]: "x" for q in qs})


def test_needs_you_lists_waiting_runs_until_answered(worker):
    w, i = grilled(worker)
    ui = actions.connect()
    assert [r["id"] for r in actions.needs_you(ui)] == [i]
    assert actions.describe(actions.needs_you(ui)[0]) == "PROJ-1 · questions to answer"
    actions.mark_seen(ui, i)
    assert actions.inbox(ui) == [] and len(actions.inbox(ui, include_seen=True)) == 1
    assert [r["id"] for r in actions.needs_you(ui)] == [i]  # seen is not answered


# --- the Streamlit app ------------------------------------------------------------------------

def test_the_app_explains_an_empty_setup(env):
    at = app()
    assert not at.exception
    assert "first Run creates it" in at.info[0].value


def test_the_overview_shows_what_needs_you(worker):
    env_mode = settings.state_dir() / "mode"
    env_mode.write_text("work\n")
    w, i = grilled(worker)
    at = app()
    assert not at.exception
    labels = [b.label for b in at.button]
    assert any("PROJ-1 · questions to answer" in label for label in labels)
    assert any("PROJ-1 · grill session" in label for label in labels)
    assert "Mode: work" in at.sidebar.caption[0].value


def test_the_grill_session_form_answers_and_the_worker_resumes(worker):
    w, i = grilled(worker)
    at = app(i)
    assert not at.exception
    assert at.title[0].value == "PROJ-1: Show the total"
    assert "Grill Session · round 1 of 3" in at.subheader[0].value
    assert [t.label for t in at.text_area] == ["1. Which endpoint?", "2. Mobile too?"]

    at.text_area[0].input("/api/total")
    at.button(key="FormSubmitter:grill-1-1-Send answers").click().run()
    assert "missing: 2" in at.error[0].value
    assert not db.round_answered(w.conn, i, 1)

    at.text_area[1].input("No.")
    at.button(key="FormSubmitter:grill-1-1-Send answers").click().run()
    assert "Answers sent" in at.success[0].value
    assert db.inbox(w.conn) == []  # opening the Run marked its events seen

    assert w.step() == i  # the worker, not the UI, resumes the Run
    assert db.get_run(w.conn, i)["gate"] == "plan_approval"


def test_plan_approval_from_the_app_ends_in_a_commit(worker):
    w = worker()
    i = queue(w)
    w.step()
    at = app(i)
    assert not at.exception
    assert "Plan Approval · plan v1" in at.subheader[0].value
    assert any("1. Add feature.txt" in m.value for m in at.markdown)
    assert at.radio[0].value is None  # nothing is approved by default
    at.button(key="FormSubmitter:plan-1-Send decision").click().run()
    assert "Choose a decision" in at.error[0].value
    at.radio[0].set_value("approve")
    at.button(key="FormSubmitter:plan-1-Send decision").click().run()
    assert "Decision sent" in at.success[0].value
    w.step()
    at = app(i)
    assert "Committed" in at.success[0].value and "agent/PROJ-1" in at.success[0].value
    assert len(at.radio) == 0 and len(at.text_area) == 0  # nothing left to decide


def test_asking_for_changes_from_the_app(worker):
    agents = Agents()
    agents.plans = ["v1 plan", "v2 plan"]
    w = worker(agents)
    i = queue(w)
    w.step()
    at = app(i)
    at.radio[0].set_value("changes")
    at.text_area[0].input("Also update the tests.")
    at.button(key="FormSubmitter:plan-1-Send decision").click().run()
    assert not at.error
    w.step()
    at = app(i)
    assert "plan v2" in at.subheader[0].value
    assert any("Plan v1 · changes" in e.label for e in at.expander)


def test_a_blocked_run_shows_its_reason(worker):
    w = worker(verify=["false"])
    i = queue(w)
    w.step()
    db.decide_plan(w.conn, db.latest_plan(w.conn, i)["id"], "approved")
    w.step()
    at = app(i)
    assert "after 2 fix attempts" in at.error[0].value
    assert at.code[0].value == "exit 1"  # the failed check's output, kept as it is


def test_an_unknown_run_is_an_error_not_a_crash(worker):
    queue(worker())
    at = app(99)
    assert not at.exception and "no Run 99" in at.error[0].value


def test_a_flagged_run_says_the_ticket_changed(worker):
    w, i = grilled(worker)
    db.set_run(w.conn, i, flagged="description edited in JIRA after the Claim")
    at = app(i)
    assert "description edited in JIRA after the Claim" in at.warning[0].value
