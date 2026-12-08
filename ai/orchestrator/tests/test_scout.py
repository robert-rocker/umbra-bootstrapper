"""The Scout against a fake JIRA (Cloud and Server), with real Runs, worktrees and the worker."""
import base64
import json
import re

import httpx
import pytest
from conftest import git

from umbra_orchestrator import notify, settings, units
from umbra_orchestrator.coder.worker import enqueue
from umbra_orchestrator.scout import match
from umbra_orchestrator.scout.jira import Issue, Jira, JiraError, adf_text
from umbra_orchestrator.scout.scout import Scout, jql
from umbra_orchestrator.state import db

ME_CLOUD = {"accountId": "acc-ana", "displayName": "Ana Pérez"}
ME_SERVER = {"name": "aperez", "displayName": "Ana Pérez"}


def adf(*paragraphs):
    return {"type": "doc", "version": 1,
            "content": [{"type": "paragraph", "content": [{"type": "text", "text": p}]} for p in paragraphs]}


class FakeJira:
    """Enough of JIRA's REST API: myself, search (enhanced on Cloud), assignee, comment."""

    def __init__(self, cloud=True):
        self.cloud = cloud
        self.issues = {}
        self.writes = []
        self.requests = []
        self.myself_status = 200

    def add(self, key, title, description="", assignee=None, status="Open", done=False, ac=None, labels=("agent-ok",),
            components=()):
        desc = adf(description) if self.cloud and description else description
        f = {"summary": title, "description": desc, "labels": list(labels),
             "components": [{"name": c} for c in components],
             "status": {"name": status, "statusCategory": {"key": "done" if done else "new"}},
             "assignee": assignee}
        if ac is not None:
            f["customfield_10050"] = adf(ac) if self.cloud else ac
        self.issues[key] = {"key": key, "fields": f}

    def me_user(self):
        return {**(ME_CLOUD if self.cloud else ME_SERVER)}

    def __call__(self, request: httpx.Request) -> httpx.Response:
        self.requests.append(request)
        api = "/rest/api/3" if self.cloud else "/rest/api/2"
        path = request.url.path
        assert path.startswith(api), path
        path = path[len(api):]
        if path == "/myself":
            return httpx.Response(self.myself_status, json=self.me_user() if self.myself_status == 200 else {})
        if path == ("/search/jql" if self.cloud else "/search"):
            body = json.loads(request.content)
            return httpx.Response(200, json=self.search(body))
        m = re.fullmatch(r"/issue/([A-Z]+-\d+)/(assignee|comment)", path)
        if m:
            key, what = m.groups()
            body = json.loads(request.content)
            self.writes.append((what, key, body))
            if what == "assignee":
                self.issues[key]["fields"]["assignee"] = {**self.me_user()}
            return httpx.Response(204 if what == "assignee" else 201, json=None if what == "assignee" else {})
        return httpx.Response(404, json={"errorMessages": [f"no {path}"]})

    def search(self, body):
        q = body["jql"]
        keys = re.search(r"key in \(([^)]*)\)", q)
        if keys:
            wanted = [k.strip() for k in keys.group(1).split(",")]
            hits = [self.issues[k] for k in wanted if k in self.issues]
        else:
            hits = [i for i in self.issues.values() if i["fields"]["assignee"] is None
                    and "agent-ok" in i["fields"]["labels"] and i["fields"]["status"]["name"] == "Open"]
        if self.cloud:
            return {"issues": hits, "isLast": True}
        return {"issues": hits, "total": len(hits), "startAt": body.get("startAt", 0)}


def config(clone, cloud=True, ac_field="customfield_10050", url=None):
    return settings.Config(
        jira=settings.Jira(project="PROJ", url=url or ("https://acme.atlassian.net" if cloud else "https://jira.acme.com"),
                           ac_field=ac_field),
        projects=[settings.Project(name="web", path=clone, aliases=["storefront"], keywords=["cart", "checkout"],
                                   setup=[], verify=["test -f feature.txt"]),
                  settings.Project(name="api", path=clone, keywords=["endpoint"], setup=[], verify=["true"])])


@pytest.fixture
def jira_env(env, clone, tmp_path):
    """make_scout(cloud=...) → (Scout, FakeJira), over the environment's database."""
    made = []

    def make_scout(cloud=True, fake=None, **kw):
        fake = fake or FakeJira(cloud)
        cfg = config(clone, cloud, **kw)
        secrets = settings.Secrets(jira_token="tok-123", jira_email="ana@example.com" if cloud else None)
        s = Scout(db.connect(settings.db_path()), cfg, Jira(cfg.jira, secrets, httpx.MockTransport(fake)))
        made.append(s)
        return s, fake

    yield make_scout
    for s in made:
        s.close()


# --- Claims -----------------------------------------------------------------------------------

def test_the_jql_is_the_plans():
    cfg = settings.Jira(project="PROJ", url="https://j.example.com")
    assert jql(cfg) == ('project = "PROJ" AND status = "Open" AND assignee is EMPTY AND labels = "agent-ok" '
                        'ORDER BY created ASC')


def test_cloud_claim_assigns_comments_and_queues_a_run(jira_env):
    s, fake = jira_env(cloud=True)
    fake.add("PROJ-1", "Cart total is wrong", "The cart shows the wrong total.", ac="Total includes taxes")
    r = s.cycle()
    assert r.claimed == ["PROJ-1 → web (cart)"]
    assert fake.writes == [
        ("assignee", "PROJ-1", {"accountId": "acc-ana"}),
        ("comment", "PROJ-1", {"body": adf("Claimed by Ana Pérez with Umbra")}),
    ]
    auth = fake.requests[0].headers["authorization"]
    assert auth == "Basic " + base64.b64encode(b"ana@example.com:tok-123").decode()
    run = db.runs(s.conn)[0]
    t = db.get_ticket(s.conn, "PROJ-1")
    assert (run["state"], run["branch"]) == ("queued", "agent/PROJ-1")
    assert (t["project"], t["ac_source"], t["acceptance_criteria"]) == ("web", "field", "Total includes taxes")
    assert t["url"] == "https://acme.atlassian.net/browse/PROJ-1"
    assert t["description"] == "The cart shows the wrong total."
    assert s.cycle().claimed == []  # assigned now: not found again


def test_server_claim_uses_a_bearer_token_and_v2(jira_env):
    s, fake = jira_env(cloud=False)
    fake.add("PROJ-2", "Checkout button", "h3. Acceptance Criteria\n* disabled while paying\nh3. Notes\nx")
    s.cycle()
    assert fake.requests[0].headers["authorization"] == "Bearer tok-123"
    assert fake.writes == [("assignee", "PROJ-2", {"name": "aperez"}),
                           ("comment", "PROJ-2", {"body": "Claimed by Ana Pérez with Umbra"})]
    t = db.get_ticket(s.conn, "PROJ-2")
    assert (t["ac_source"], t["acceptance_criteria"]) == ("description", "* disabled while paying")


def test_a_ticket_matching_no_project_is_left_for_the_team(jira_env):
    s, fake = jira_env()
    fake.add("PROJ-3", "Update the brand colors", "Marketing wants teal.")
    r = s.cycle()
    assert r.claimed == [] and r.skipped == ["PROJ-3: matches no Active Project"]
    assert fake.writes == [] and db.runs(s.conn) == []


def test_dry_run_writes_nothing(jira_env):
    s, fake = jira_env()
    fake.add("PROJ-4", "Storefront banner", "")
    r = s.cycle(dry_run=True)
    assert r.claimed == ["PROJ-4 → web (storefront)"]
    assert fake.writes == [] and db.runs(s.conn) == []


def test_cloud_needs_an_email(env):
    cfg = settings.Jira(project="PROJ", url="https://acme.atlassian.net")
    with pytest.raises(JiraError, match="JIRA_EMAIL"):
        Jira(cfg, settings.Secrets(jira_token="t"))


def test_a_refused_token_says_what_to_check(jira_env):
    s, fake = jira_env()
    fake.myself_status = 401
    with pytest.raises(JiraError, match="refused the token \\(401\\): check JIRA_TOKEN and JIRA_EMAIL"):
        s.jira.me()


def test_cloud_search_follows_next_page_tokens(env):
    pages = [{"issues": [{"key": "PROJ-1", "fields": {"summary": "a"}}], "nextPageToken": "p2", "isLast": False},
             {"issues": [{"key": "PROJ-2", "fields": {"summary": "b"}}], "isLast": True}]
    seen = []

    def handler(request):
        seen.append(json.loads(request.content).get("nextPageToken"))
        return httpx.Response(200, json=pages[len(seen) - 1])

    j = Jira(settings.Jira(project="PROJ", url="https://acme.atlassian.net"), settings.Secrets(jira_token="t", jira_email="e"),
             httpx.MockTransport(handler))
    assert [i.key for i in j.search("x")] == ["PROJ-1", "PROJ-2"] and seen == [None, "p2"]


# --- watching Claimed Tickets -----------------------------------------------------------------

def claimed_and_waiting(jira_env, make, cloud=True):
    """A Claimed Ticket whose Run waits at Plan Approval, with its worktree."""
    s, fake = jira_env(cloud=cloud)
    fake.add("PROJ-1", "Cart total", "The cart total.", ac="Shows taxes")
    s.cycle()
    w = make(path=settings.db_path())
    w.step()
    return s, fake, w, db.runs(s.conn)[0]["id"]


def test_a_reassigned_ticket_cancels_its_run_and_keeps_the_branch(jira_env, make, clone):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    path = db.get_run(s.conn, i)["worktree"]
    fake.issues["PROJ-1"]["fields"]["assignee"] = {"accountId": "acc-bob", "displayName": "Bob"}
    r = s.cycle()
    run = db.get_run(s.conn, i)
    assert run["state"] == "cancelled" and "reassigned to Bob" in run["blocked_reason"]
    assert r.cancelled == ["PROJ-1: the Ticket was reassigned to Bob"]
    assert not (clone.parent / path).exists()
    assert git(clone, "rev-parse", "--verify", "agent/PROJ-1")  # the branch stays
    assert db.inbox(s.conn)[-1]["kind"] == "ticket_changed"
    db.decide_plan(s.conn, db.latest_plan(s.conn, i)["id"], "approved")
    assert w.step() is None  # a cancelled Run is never resumed
    assert [x[0] for x in fake.writes] == ["assignee", "comment"]  # the Claim's two writes, nothing since


def test_a_closed_or_missing_ticket_cancels_its_run(jira_env, make):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    fake.issues["PROJ-1"]["fields"]["status"] = {"name": "Done", "statusCategory": {"key": "done"}}
    s.cycle()
    assert db.get_run(s.conn, i)["blocked_reason"] == "the Ticket was closed (Done)"


def test_a_running_run_is_left_to_the_worker(jira_env, make):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    db.set_run(s.conn, i, state="running")
    del fake.issues["PROJ-1"]
    assert s.cycle().cancelled == []
    assert db.get_run(s.conn, i)["state"] == "running"
    db.set_run(s.conn, i, state="waiting")
    assert s.cycle().cancelled == ["PROJ-1: the Ticket is no longer found in JIRA (deleted or moved)"]


def test_an_edited_ticket_flags_its_run_once(jira_env, make):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    fake.issues["PROJ-1"]["fields"]["customfield_10050"] = adf("Shows taxes and shipping")
    r = s.cycle()
    run = db.get_run(s.conn, i)
    assert run["state"] == "waiting" and run["flagged"] == "Acceptance Criteria edited in JIRA after the Claim"
    assert r.flagged and s.cycle().flagged == []
    assert sum(e["kind"] == "ticket_changed" for e in db.inbox(s.conn)) == 1


def test_the_scout_and_the_worker_never_undo_each_other(jira_env, make):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    assert db.transition(s.conn, i, ("queued", "waiting"), "cancelled")
    assert not db.transition(s.conn, i, ("waiting",), "running")
    assert db.get_run(s.conn, i)["state"] == "cancelled"


# --- matching and Acceptance Criteria ---------------------------------------------------------

def issue(title="", description="", ac="", components=()):
    return Issue(key="PROJ-1", title=title, description=description, ac_field=ac, components=list(components))


def test_names_and_aliases_outweigh_keywords(clone):
    projects = config(clone).projects
    assert match.best_project(issue("New endpoint for the storefront"), projects).project.name == "web"
    assert match.best_project(issue("New endpoint", "for the checkout"), projects).project.name == "web"  # tie: first
    assert match.best_project(issue("Endpoint", components=["api"]), projects).project.name == "api"
    assert match.best_project(issue("Cartography"), projects) is None  # whole words only


@pytest.mark.parametrize("description", [
    "Intro\nh3. Acceptance Criteria\n* a\n* b\nh3. Notes\nignored",
    "Intro\n## Acceptance criteria\n- a\n- b\n## Notes\nignored",
    "Intro\n*Acceptance Criteria:*\n- a\n- b\n*Notes*\nignored",
    "Intro\n### Criterios de aceptación\n- a\n- b",
])
def test_the_ac_section_is_found_in_any_markup(description):
    assert [ln.strip("*- ") for ln in match.ac_section(description).splitlines()] == ["a", "b"]


@pytest.mark.parametrize("field,description,source", [
    ("Shows taxes", "", "field"),
    ("", "## Acceptance Criteria\nShows taxes", "description"),
    ("Shows taxes.", "## Acceptance Criteria\n- shows taxes", "field"),  # the same, written differently
    ("Shows taxes", "## Acceptance Criteria\nShows shipping", "conflict"),
    ("", "No section here", "none"),
])
def test_where_the_acceptance_criteria_come_from(field, description, source):
    text, got = match.acceptance_criteria(issue(description=description, ac=field))
    assert got == source
    if source == "conflict":
        assert "Shows taxes" in text and "Shows shipping" in text


def test_adf_becomes_plain_text():
    doc = {"type": "doc", "content": [
        {"type": "heading", "attrs": {"level": 2}, "content": [{"type": "text", "text": "Acceptance Criteria"}]},
        {"type": "bulletList", "content": [
            {"type": "listItem", "content": [{"type": "paragraph", "content": [{"type": "text", "text": "one"}]}]},
            {"type": "listItem", "content": [{"type": "paragraph", "content": [
                {"type": "text", "text": "two, ask "}, {"type": "mention", "attrs": {"text": "@Bob"}}]}]}]},
        {"type": "paragraph", "content": [{"type": "text", "text": "a"}, {"type": "hardBreak"},
                                          {"type": "text", "text": "b"}]}]}
    text = adf_text(doc)
    assert text.startswith("## Acceptance Criteria\n- one\n- two, ask @Bob\n")
    assert match.ac_section(text).splitlines()[:2] == ["- one", "- two, ask @Bob"]


# --- notifications ----------------------------------------------------------------------------

class Recorder:
    def __init__(self, rc=0):
        self.calls, self.rc = [], rc

    def __call__(self, argv, **kw):
        import subprocess
        self.calls.append(argv)
        return subprocess.CompletedProcess(argv, self.rc, "", "")


def test_a_toast_carries_the_event_and_links_to_its_run(monkeypatch):
    monkeypatch.setattr(notify.shutil, "which", lambda n: "/mnt/c/ps/powershell.exe" if n == "powershell.exe" else None)
    argv = notify.toast_argv("PROJ-1 · Plan to approve", "it's <ready> & waiting", "http://localhost:8501/?run=3")
    assert argv[0] == "/mnt/c/ps/powershell.exe" and argv[-2] == "-EncodedCommand"
    script = base64.b64decode(argv[-1]).decode("utf-16-le")
    assert "it''s &lt;ready&gt; &amp; waiting" in script  # XML-escaped, then quoted for PowerShell
    assert 'launch="http://localhost:8501/?run=3"' in script and notify.APP_ID in script


def test_flush_sends_each_event_once(env, make, monkeypatch):
    w = make(path=settings.db_path())
    i = enqueue(w.conn, key="PROJ-1", project="web", title="t", url="u", acceptance_criteria="x")
    db.add_attention(w.conn, i, "plan_approval", "PROJ-1: plan v1 to approve")
    monkeypatch.setenv("WSL_DISTRO_NAME", "Ubuntu")
    monkeypatch.setattr(notify.shutil, "which", lambda n: "/x/powershell.exe" if n == "powershell.exe" else None)
    rec = Recorder()
    assert notify.flush(w.conn, "work", rec) == 1
    assert rec.calls[0][0] == "/x/powershell.exe"
    assert notify.flush(w.conn, "work", rec) == 0 and len(rec.calls) == 1
    assert db.inbox(w.conn)[0]["notified_at"] is not None


def test_personal_mode_captures_an_anytype_task(env, make):
    w = make(path=settings.db_path())
    i = enqueue(w.conn, key="PROJ-1", project="web", title="t", url="u", acceptance_criteria="x")
    db.add_attention(w.conn, i, "blocked", "PROJ-1: ask @Bob")
    rec = Recorder()
    notify.flush(w.conn, "personal", rec)
    argv = rec.calls[0]
    assert argv[1:3] == ["-I", str(notify.CAPTURE)] and notify.CAPTURE.exists()
    assert argv[3] == f"Umbra: PROJ-1: ask  at Bob http://localhost:8501/?run={i}"


def test_work_mode_without_wsl_or_a_desktop_keeps_the_inbox_only(env, make, monkeypatch):
    w = make(path=settings.db_path())
    i = enqueue(w.conn, key="PROJ-1", project="web", title="t", url="u", acceptance_criteria="x")
    db.add_attention(w.conn, i, "done", "PROJ-1: committed")
    monkeypatch.delenv("WSL_DISTRO_NAME", raising=False)
    monkeypatch.setattr(notify, "in_wsl", lambda: False)
    monkeypatch.setattr(notify.shutil, "which", lambda n: None)
    assert notify.flush(w.conn, "work", Recorder()) == 0
    assert db.inbox(w.conn)[0]["notified_at"] is not None  # stamped: not tried again every 5 s


# --- systemd units ----------------------------------------------------------------------------

def test_units_run_each_service_from_this_checkout(env, monkeypatch, tmp_path):
    monkeypatch.setattr(units.shutil, "which", lambda n: "/home/user/.local/bin/uv")
    monkeypatch.setenv("PATH", "/home/user/.local/bin:/usr/bin:/mnt/c/Windows/System32")
    paths = units.write(tmp_path)
    assert [p.name for p in paths] == ["umbra-orchestrator-worker.service", "umbra-orchestrator-scout.service",
                                       "umbra-orchestrator-ui.service"]
    worker, scout, ui = (p.read_text() for p in paths)
    assert f"WorkingDirectory={units.AI_ROOT}\n" in worker
    assert "Environment=PATH=/home/user/.local/bin:/usr/bin:/mnt/c/Windows/System32\n" in worker
    assert ("ExecStart=/home/user/.local/bin/uv run --frozen --package umbra-orchestrator "
            "umbra-orchestrator worker") in worker
    assert "umbra-orchestrator scout\n" in scout and "--extra ui umbra-orchestrator ui\n" in ui
    assert "Restart=on-failure" in ui and "WantedBy=default.target" in ui


def test_a_run_cancelled_after_the_worker_picked_it_stays_cancelled(jira_env, make):
    s, fake, w, i = claimed_and_waiting(jira_env, make)
    db.decide_plan(s.conn, db.latest_plan(s.conn, i)["id"], "approved")
    job = w.next_run()  # the worker has chosen it...
    fake.issues["PROJ-1"]["fields"]["assignee"] = {"accountId": "acc-bob", "displayName": "Bob"}
    s.cycle()  # ...and the Scout cancels it before the worker starts
    w.next_run = lambda: job
    w.step()
    assert db.get_run(s.conn, i)["state"] == "cancelled" and db.get_run(s.conn, i)["commit_sha"] is None
