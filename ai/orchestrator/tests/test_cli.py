import json

from umbra_orchestrator import cli


def run(capsys, *args):
    rc = cli.main(list(args))
    out = capsys.readouterr()
    return rc, out.out, out.err


def test_check_passes_when_everything_is_in_place(env, capsys):
    env.mode("work")
    env.config_file(f'[jira]\nproject = "PROJ"\nurl = "https://j.example.com"\n\n[[projects]]\nname = "a"\npath = "{env.root}"\n')
    env.secrets("JIRA_TOKEN=s3cret-token\n")
    rc, out, _ = run(capsys, "check")
    assert rc == 0, out
    assert "mode: work" in out and "ok" in out and "s3cret-token" not in out


def test_check_lists_every_problem_and_exits_1(env, capsys):
    env.config_file()  # the example's ~/work/checkout does not exist here
    env.secrets("JIRA_TOKEN=t\n", perm=0o644)
    rc, out, _ = run(capsys, "check")
    assert rc == 1
    assert "umbra mode set" in out and "chmod 600" in out and "checkout" in out and "not found" in out


def test_check_json(env, capsys):
    env.mode("personal")
    rc, out, _ = run(capsys, "check", "--json")
    report = json.loads(out)
    assert rc == 1 and report["mode"] == "personal" and report["ok"] is False
    assert any("orchestrator.toml" in p for p in report["problems"])


def test_unknown_command_exits_2(env, capsys):
    rc, _, err = run(capsys, "fly")
    assert rc == 2 and "invalid choice" in err


def test_check_refuses_a_gate_profile_the_mode_does_not_allow(env, capsys):
    env.mode("work")
    env.config_file(f'[jira]\nproject = "PROJ"\nurl = "https://j.example.com"\n[profiles]\nplanning = "agy-deep"\n'
                    f'[[projects]]\nname = "a"\npath = "{env.root}"\n')
    env.secrets("JIRA_TOKEN=t\n")
    rc, out, _ = run(capsys, "check")
    assert rc == 1 and "planning: Profile agy-deep uses agy, which is not allowed in work Mode" in out


def test_check_reports_the_schema_version(env, capsys):
    from umbra_orchestrator import settings
    from umbra_orchestrator.state import db

    db.connect(settings.db_path()).close()
    env.mode("personal")
    _rc, out, _ = run(capsys, "check", "--json")
    assert json.loads(out)["schema_version"] == db.SCHEMA_VERSION


def test_smoke_runs_each_gates_agent_once_and_flags_a_new_cli_version(env, capsys, monkeypatch):
    import subprocess

    from umbra_orchestrator import cli as c

    env.mode("work")
    env.config_file('[jira]\nproject = "PROJ"\nurl = "https://j.example.com"\n[profiles]\nverification = "copilot"\n')
    calls = []

    def fake(argv, **kw):
        calls.append(argv)
        if argv[-1] == "--version":
            return subprocess.CompletedProcess(argv, 0, "2.1.339 (Claude Code)\n" if argv[0] == "claude" else "9.9.9\n", "")
        if argv[0] == "claude":
            return subprocess.CompletedProcess(argv, 0, json.dumps({"is_error": False, "result": "",
                                                                    "structured_output": {"ok": True}}), "")
        return subprocess.CompletedProcess(argv, 1, "", "not logged in")

    monkeypatch.setattr(c, "smoke", lambda runner=fake, _s=c.smoke: _s(runner))
    rc, out, _ = run(capsys, "smoke")
    assert rc == 1
    lines = out.splitlines()
    assert "identification" in lines[0] and "ok in" in lines[0] and "tested with" not in lines[0]
    assert "verification" in lines[2] and "copilot" in lines[2] and "tested with 1.0.122" in lines[2]
    assert "FAIL" in lines[2] and "not logged in" in lines[2]
    assert all("--permission-mode" not in a or a[a.index("--permission-mode") + 1] == "plan" for a in calls)


def _coder_env(env, tmp_path):
    import subprocess
    repo = tmp_path / "web"
    repo.mkdir()
    for args in (["init", "-q", "-b", "main"], ["config", "user.name", "Op"], ["config", "user.email", "op@e"],
                 ["commit", "-q", "--allow-empty", "-m", "init"]):
        subprocess.run(["git", "-C", str(repo), *args], check=True)
    env.mode("work")
    env.config_file(f'[jira]\nproject = "PROJ"\nurl = "https://j.example.com"\n\n[[projects]]\nname = "web"\npath = "{repo}"\n'
                    f'verify = ["true"]\n')
    return repo


def test_enqueue_runs_and_retry(env, capsys, tmp_path):
    _coder_env(env, tmp_path)
    ac = tmp_path / "ac.md"
    ac.write_text("- shows the total\n")
    rc, out, _ = run(capsys, "enqueue", "PROJ-7", "--project", "web", "--title", "Total",
                     "--ac-file", str(ac))
    assert rc == 0 and "Run 1 queued for PROJ-7 on agent/PROJ-7" in out
    from umbra_orchestrator import settings
    from umbra_orchestrator.state import db
    conn = db.connect(settings.db_path())
    t = db.get_ticket(conn, "PROJ-7")
    assert (t["url"], t["ac_source"], t["acceptance_criteria"]) == (
        "https://j.example.com/browse/PROJ-7", "field", "- shows the total\n")
    rc, out, _ = run(capsys, "runs")
    assert rc == 0 and "PROJ-7" in out and "queued" in out and "identification" in out
    rc, _, err = run(capsys, "retry", "1")
    assert rc == 1 and "queued, not blocked" in err
    rc, _, err = run(capsys, "enqueue", "PROJ-7", "--project", "web", "--title", "Total")
    assert rc == 1 and "already has an active Run" in err


def test_enqueue_refuses_an_unknown_project(env, capsys, tmp_path):
    _coder_env(env, tmp_path)
    rc, _, err = run(capsys, "enqueue", "PROJ-7", "--project", "api", "--title", "t")
    assert rc == 1 and "no Active Project 'api'" in err


def test_worker_needs_a_mode(env, capsys):
    rc, _, err = run(capsys, "worker", "--once")
    assert rc == 1 and "umbra mode set" in err


def test_worker_once_with_nothing_queued_exits_0(env, capsys, tmp_path):
    _coder_env(env, tmp_path)
    rc, _, err = run(capsys, "worker", "--once")
    assert rc == 0, err
    rc, out, _ = run(capsys, "runs")
    assert out == ""


def test_ui_serves_streamlit_on_localhost_only(env, capsys, monkeypatch):
    calls = []
    monkeypatch.setattr("subprocess.call", lambda argv: calls.append(argv) or 0)
    rc, _, _ = run(capsys, "ui", "--port", "8600")
    assert rc == 0
    argv = calls[0]
    assert argv[1:4] == ["-m", "streamlit", "run"] and argv[4].endswith("ui/app.py")
    assert argv[argv.index("--server.address") + 1] == "127.0.0.1"
    assert argv[argv.index("--server.port") + 1] == "8600"


def test_check_asks_for_the_email_on_atlassian_cloud(env, capsys):
    env.mode("work")
    env.config_file(f'[jira]\nproject = "PROJ"\nurl = "https://acme.atlassian.net"\n\n[[projects]]\nname = "a"\npath = "{env.root}"\n')
    env.secrets("JIRA_TOKEN=t\n")
    rc, out, _ = run(capsys, "check")
    assert rc == 1 and "is Atlassian Cloud: add JIRA_EMAIL" in out


def test_scout_dry_run_prints_what_it_would_claim(env, capsys, monkeypatch, tmp_path):
    import httpx
    from test_scout import FakeJira, config

    from umbra_orchestrator import settings
    from umbra_orchestrator.scout import scout as scout_mod
    from umbra_orchestrator.scout.jira import Jira
    from umbra_orchestrator.state import db

    env.mode("work")
    fake = FakeJira(cloud=False)
    fake.add("PROJ-9", "Cart badge", "")
    fake.add("PROJ-10", "Brand colors", "")
    cfg = config(tmp_path, cloud=False)

    def fake_open():
        return scout_mod.Scout(db.connect(settings.db_path()), cfg,
                               Jira(cfg.jira, settings.Secrets(jira_token="t"), httpx.MockTransport(fake)))

    monkeypatch.setattr(scout_mod, "open_scout", fake_open)
    rc, out, _ = run(capsys, "scout", "--dry-run")
    assert rc == 0
    assert 'JQL: project = "PROJ" AND status = "Open"' in out and "as: Ana Pérez" in out
    assert "would claim: PROJ-9 → web (cart)" in out and "left for the team: PROJ-10" in out
    assert fake.writes == []


def test_scout_needs_rest(env, capsys):
    env.mode("work")
    env.config_file('[jira]\nproject = "PROJ"\nurl = "https://j.example.com"\ntransport = "mcp"\n')
    env.secrets("JIRA_TOKEN=t\n")
    rc, _, err = run(capsys, "scout", "--once")
    assert rc == 1 and 'use "rest"' in err


def test_units_writes_three_services(env, capsys, monkeypatch):
    from umbra_orchestrator import units
    monkeypatch.setattr(units.shutil, "which", lambda n: "/usr/bin/uv")
    rc, out, _ = run(capsys, "units")
    assert rc == 0 and "systemctl --user enable --now umbra-orchestrator-worker" in out
    assert len(list((env.root / ".config" / "systemd" / "user").glob("umbra-orchestrator-*.service"))) == 3
