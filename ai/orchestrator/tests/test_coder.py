"""The Coder end to end: a real git clone, a real SQLite file and LangGraph checkpoints, fake Agents."""
from pathlib import Path

import pytest
from conftest import Agents, git

from umbra_orchestrator import settings
from umbra_orchestrator.agents import Access, AgentError
from umbra_orchestrator.coder import checks, worktree
from umbra_orchestrator.coder.worker import WorkerBusy, enqueue
from umbra_orchestrator.state import db


def ticket(w, key="PROJ-1", ac="The page shows the total."):
    return enqueue(w.conn, key=key, project="web", title="Show the total", url=f"https://jira.example.com/{key}",
                   description="Customers want the total.", acceptance_criteria=ac)


def run(w, i):
    return db.get_run(w.conn, i)


def approve(w, i, decision="approved", feedback=None):
    db.decide_plan(w.conn, db.latest_plan(w.conn, i)["id"], decision, feedback)


def answer_round(w, i, n, text="Yes."):
    for q in db.questions(w.conn, i, round=n):
        db.answer(w.conn, q["id"], text)


# --- the happy path ---------------------------------------------------------------------------

def test_a_ticket_reaches_a_local_commit_through_plan_approval(make, clone, tmp_path):
    w = make()
    i = ticket(w)
    assert w.step() == i
    r = run(w, i)
    assert (r["state"], r["gate"]) == ("waiting", "plan_approval")
    assert Path(r["worktree"]) == tmp_path / "wt" / "web" / "PROJ-1"
    assert db.latest_plan(w.conn, i)["body"] == "1. Add feature.txt"
    assert [e["kind"] for e in db.inbox(w.conn)] == ["plan_approval"]
    assert w.step() is None  # nothing to do until the operator decides

    approve(w, i)
    assert w.step() == i
    r = run(w, i)
    assert r["state"] == "done" and r["worktree"] is None
    assert git(clone, "rev-parse", "agent/PROJ-1") == r["commit_sha"]
    msg = git(clone, "log", "-1", "--format=%an%n%B", "agent/PROJ-1")
    assert msg.startswith("Operator\nPROJ-1: Show the total\n\nhttps://jira.example.com/PROJ-1")
    assert "Plan v1 approved in Umbra. Checks passed: test -f feature.txt." in msg
    assert git(clone, "show", "agent/PROJ-1:feature.txt") == "done"
    assert git(clone, "rev-parse", "agent/PROJ-1~1") == git(clone, "rev-parse", "origin/main")
    assert not (tmp_path / "wt" / "web" / "PROJ-1").exists()
    assert git(clone, "status", "--porcelain") == ""  # the operator's own checkout is untouched
    assert [e["kind"] for e in db.inbox(w.conn)][-1] == "done"


def test_each_gate_asks_its_profile_with_the_right_access(make):
    agents = Agents()
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    assert agents.gates() == ["identification", "planning", "verification"]
    (_, ident), (_, plan), (_, ver) = agents.calls
    assert ident.access is Access.READ and ident.schema is not None
    assert plan.access is Access.READ and plan.schema is not None
    assert ver.access is Access.EDIT and ver.schema is None and ver.extra_dirs == []
    assert "The page shows the total." in ident.prompt and "The page shows the total." in ver.prompt
    assert "1. Add feature.txt" in ver.prompt and "`test -f feature.txt`" in ver.prompt


# --- the Grill Session ------------------------------------------------------------------------

def test_the_grill_session_pauses_until_every_question_is_answered(make):
    agents = Agents()
    agents.identify = [{"summary": "s", "questions": ["Which endpoint?", "Mobile too?"]}]
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    r = run(w, i)
    assert (r["state"], r["gate"]) == ("waiting", "grill_session")
    qs = db.questions(w.conn, i, round=1)
    assert [q["text"] for q in qs] == ["Which endpoint?", "Mobile too?"]
    assert db.inbox(w.conn)[0]["message"] == "PROJ-1: 2 question(s), round 1 of 3"

    db.answer(w.conn, qs[0]["id"], "/api/total")
    assert w.step() is None  # half answered: still waiting
    db.answer(w.conn, qs[1]["id"], "No.")
    assert w.step() == i
    assert run(w, i)["gate"] == "plan_approval" and run(w, i)["grill_rounds"] == 1
    second_identify, plan = agents.calls[1][1], agents.calls[2][1]
    assert "Q: Which endpoint?\n  A: /api/total" in second_identify.prompt
    assert "A: No." in plan.prompt
    assert "can answer 2 more round(s)" in second_identify.prompt


def test_a_fourth_round_of_questions_blocks_the_run(make):
    agents = Agents()
    agents.identify = [{"summary": "s", "questions": [f"Question {n}?"]} for n in range(1, 5)]
    w = make(agents=agents)
    i = ticket(w)
    for n in (1, 2, 3):
        w.step()
        assert run(w, i)["gate"] == "grill_session"
        answer_round(w, i, n)
    w.step()
    r = run(w, i)
    assert r["state"] == "blocked" and r["grill_rounds"] == 3
    assert "reached 3 rounds" in r["blocked_reason"] and "Question 4?" in r["blocked_reason"]
    assert db.questions(w.conn, i, round=4) == []
    assert "planning" not in agents.gates()
    with pytest.raises(db.StateError, match="limit"):
        w.retry(i)


@pytest.mark.parametrize("ac,expected", [("", "no Acceptance Criteria"), (None, "disagree")])
def test_missing_or_conflicting_acceptance_criteria_are_always_asked(make, ac, expected):
    w = make()
    if ac is None:
        i = enqueue(w.conn, key="PROJ-1", project="web", title="t", url="u", acceptance_criteria="A\n---\nB",
                    ac_source="conflict")
    else:
        i = ticket(w, ac=ac)
    w.step()
    assert run(w, i)["gate"] == "grill_session"
    assert expected in db.questions(w.conn, i, round=1)[0]["text"]


# --- Plan Approval ----------------------------------------------------------------------------

def test_changes_to_the_plan_send_it_back_to_planning(make):
    agents = Agents()
    agents.plans = ["v1 plan", "v2 plan"]
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i, "changes", "Also update the tests.")
    w.step()
    p = db.latest_plan(w.conn, i)
    assert (p["version"], p["body"], p["decision"]) == (2, "v2 plan", None)
    replan = agents.calls[2][1].prompt
    assert "Also update the tests." in replan and "v1 plan" in replan
    approve(w, i)
    w.step()
    assert run(w, i)["state"] == "done"
    assert "Plan v2 approved" in git(w.deps.config.projects[0].path, "log", "-1", "--format=%B", "agent/PROJ-1")


def test_a_rejected_plan_cancels_the_run_and_keeps_the_branch(make, clone, tmp_path):
    w = make()
    i = ticket(w)
    w.step()
    approve(w, i, "rejected", "Not now.")
    w.step()
    r = run(w, i)
    assert r["state"] == "cancelled" and r["commit_sha"] is None and "Not now." in r["blocked_reason"]
    assert not (tmp_path / "wt" / "web" / "PROJ-1").exists()
    assert git(clone, "rev-parse", "agent/PROJ-1") == git(clone, "rev-parse", "origin/main")


# --- Verification -----------------------------------------------------------------------------

def test_a_failed_check_gets_a_fix_attempt_with_its_output(make, clone):
    agents = Agents()
    agents.edits = [lambda cwd: (cwd / "feature.txt").write_text("draft\n"),
                    lambda cwd: (cwd / "feature.txt").write_text("done\n")]
    w = make(verify=["grep -q done feature.txt || { echo 'expected done'; exit 1; }"], agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    r = run(w, i)
    assert r["state"] == "done" and r["fix_attempts"] == 1
    fix_prompt = agents.calls[-1][1].prompt
    assert "Fix attempt 1 of 2" in fix_prompt and "expected done" in fix_prompt
    assert agents.calls[-1][1].access is Access.EDIT


def test_verification_blocks_after_two_fix_attempts_without_a_commit(make, clone, tmp_path):
    w = make(verify=["false"])
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    r = run(w, i)
    assert r["state"] == "blocked" and r["fix_attempts"] == 2 and r["commit_sha"] is None
    assert "after 2 fix attempts: `false` failed" in r["blocked_reason"]
    assert (tmp_path / "wt" / "web" / "PROJ-1" / "feature.txt").exists()  # kept to look at
    assert git(clone, "rev-parse", "agent/PROJ-1") == git(clone, "rev-parse", "origin/main")
    assert db.inbox(w.conn)[-1]["kind"] == "blocked"


def test_an_agent_that_changes_nothing_blocks_the_run(make):
    agents = Agents()
    agents.edits = [lambda cwd: None]
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    assert run(w, i)["blocked_reason"] == "the Agent changed nothing"


def test_an_agent_commit_is_refused(make):
    agents = Agents()

    def sneaky(cwd):
        (cwd / "feature.txt").write_text("done\n")
        git(cwd, "add", ".")
        git(cwd, "commit", "-q", "-m", "mine")

    agents.edits = [sneaky]
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    assert "made commits itself" in run(w, i)["blocked_reason"]


def test_no_verify_commands_blocks_before_any_edit(make):
    agents = Agents()
    w = make(verify=None, agents=agents)  # no package.json in the clone
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    assert "no verify commands" in run(w, i)["blocked_reason"]
    assert "verification" not in agents.gates()
    w.retry(i)  # once orchestrator.toml has them and the worker restarts


def test_a_failed_setup_blocks_without_fix_attempts(make):
    agents = Agents()
    w = make(setup=["echo 'registry down' >&2; exit 1"], agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    r = run(w, i)
    assert r["state"] == "blocked" and "registry down" in r["blocked_reason"] and r["fix_attempts"] == 0
    assert "verification" not in agents.gates()
    w.retry(i)  # once the registry is back


# --- failures, retry and recovery -------------------------------------------------------------

def test_an_agent_failure_blocks_and_retry_continues_from_that_gate(make):
    agents = Agents()
    agents.edits = [AgentError("claude timed out after 1800 s")]
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    w.step()
    r = run(w, i)
    assert r["state"] == "blocked" and r["blocked_reason"] == "verification failed: claude timed out after 1800 s"
    assert f"umbra-orchestrator retry {i}" in db.inbox(w.conn)[-1]["message"]

    w.retry(i)
    assert run(w, i)["state"] == "queued" and run(w, i)["blocked_reason"] is None
    w.step()
    assert run(w, i)["state"] == "done"
    assert agents.gates() == ["identification", "planning", "verification", "verification"]


def test_a_worker_that_stops_mid_run_is_picked_up_by_the_next(make, tmp_path):
    agents = Agents()
    agents.edits = [KeyboardInterrupt()]  # the process is stopped while the Agent works
    w = make(agents=agents)
    i = ticket(w)
    w.step()
    approve(w, i)
    with pytest.raises(KeyboardInterrupt):
        w.step()
    assert run(w, i)["state"] == "running"
    w.close()

    again = Agents()
    w2 = make(agents=again)  # a new process: new connections, the same file
    assert w2.recover() == [i]
    w2.step()
    assert run(w2, i)["state"] == "done"
    assert again.gates() == ["verification"]  # Identification and Planning are not redone


def test_an_existing_branch_blocks_and_is_retryable(make, clone):
    git(clone, "branch", "agent/PROJ-1")
    w = make()
    i = ticket(w)
    w.step()
    r = run(w, i)
    assert r["state"] == "blocked" and "already exists" in r["blocked_reason"]
    git(clone, "branch", "-D", "agent/PROJ-1")
    w.retry(i)
    w.step()
    assert run(w, i)["gate"] == "plan_approval"


def test_waiting_runs_do_not_block_the_queue(make):
    w = make()
    a = ticket(w, "PROJ-1")
    b = ticket(w, "PROJ-2")
    assert w.step() == a
    assert w.step() == b
    assert run(w, a)["state"] == run(w, b)["state"] == "waiting"
    approve(w, b)
    assert w.step() == b


def test_only_one_worker_per_database(make, tmp_path):
    w1, w2 = make(), make()
    w1.lock(tmp_path / "worker.lock")
    with pytest.raises(WorkerBusy):
        w2.lock(tmp_path / "worker.lock")


def test_only_blocked_runs_can_be_retried(make):
    w = make()
    i = ticket(w)
    with pytest.raises(db.StateError, match="queued, not blocked"):
        w.retry(i)


# --- the project's commands -------------------------------------------------------------------

@pytest.mark.parametrize("lockfile,install,pm", [
    ("pnpm-lock.yaml", "pnpm install --frozen-lockfile", "pnpm"),
    ("yarn.lock", "yarn install --frozen-lockfile", "yarn"),
    ("package-lock.json", "npm ci", "npm"),
    (None, "npm install", "npm"),
])
def test_setup_and_verify_default_to_package_json(tmp_path, lockfile, install, pm):
    (tmp_path / "package.json").write_text('{"scripts": {"test": "vitest", "lint": "eslint .", "dev": "vite"}}')
    if lockfile:
        (tmp_path / lockfile).write_text("")
    p = settings.Project(name="web", path=tmp_path)
    assert checks.setup_commands(p, tmp_path) == [install]
    assert checks.verify_commands(p, tmp_path) == [f"{pm} run lint", f"{pm} run test"]


def test_configured_commands_win_and_run_with_ci_set(tmp_path):
    p = settings.Project(name="web", path=tmp_path, setup=[], verify=['test "$CI" = true'])
    (tmp_path / "package.json").write_text('{"scripts": {"test": "x"}}')
    assert checks.setup_commands(p, tmp_path) == []
    assert checks.run(checks.verify_commands(p, tmp_path), tmp_path).ok


def test_a_check_stops_at_the_first_failure(tmp_path):
    r = checks.run(["true", "echo boom; exit 3", "touch never"], tmp_path)
    assert (r.ok, r.command, r.output) == (False, "echo boom; exit 3", "boom")
    assert not (tmp_path / "never").exists()


def test_a_worktree_without_origin_starts_from_head(tmp_path):
    repo = tmp_path / "solo"
    repo.mkdir()
    git(repo, "init", "-q", "-b", "main")
    git(repo, "-c", "user.name=t", "-c", "user.email=t@e", "commit", "-q", "--allow-empty", "-m", "x")
    base = worktree.create(repo, tmp_path / "wt", "agent/X-1")
    assert base == git(repo, "rev-parse", "HEAD")
    assert worktree.create(repo, tmp_path / "wt", "agent/X-1") == base  # reused after a crash
    worktree.remove(repo, tmp_path / "wt")
    assert git(repo, "rev-parse", "agent/X-1") == base
