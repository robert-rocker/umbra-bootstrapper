"""umbra-orchestrator: the commands `umbra` will start, stop and report on (ADR 0054).

`check` and `smoke` look at the setup; `scout` Claims Tickets; `worker`, `runs` and `retry` drive
the Coder, and `enqueue` queues a Ticket by hand; `ui` serves the operator's inbox; `units` writes
the systemd --user units that keep the worker, the Scout and the UI running.
"""
from __future__ import annotations

import argparse
import json
import logging
import subprocess
import sys
import tempfile
from pathlib import Path

from . import agents, lock, notify, settings, units
from .coder import worker as coder_worker
from .scout import scout as scout_mod
from .scout.jira import JiraError
from .state import db


def check() -> dict:
    report: dict = {"mode": None, "config": str(settings.config_path()), "secrets": str(settings.secrets_path()),
                    "database": str(settings.db_path()), "projects": [], "problems": []}
    problems = report["problems"]
    try:
        report["mode"] = settings.read_mode()
    except settings.SettingsError as e:
        problems.append(str(e))
    try:
        cfg = settings.load_config()
        report["jira"] = {"url": cfg.jira.url, "project": cfg.jira.project, "label": cfg.jira.label,
                          "transport": cfg.jira.transport}
        report["profiles"] = cfg.profiles.model_dump()
        for p in cfg.projects:
            found = p.path.is_dir()
            report["projects"].append({"name": p.name, "path": str(p.path), "found": found})
            if not found:
                problems.append(f"project {p.name}: {p.path} not found")
        if report["mode"]:
            for gate, name in cfg.profiles.model_dump().items():
                try:
                    agents.resolve(name, report["mode"])
                except agents.AgentError as e:
                    problems.append(f"{gate}: {e}")
        if not cfg.projects:
            problems.append(f"{settings.config_path()}: no [[projects]]: the Scout would Claim nothing")
    except settings.SettingsError as e:
        problems.append(str(e))
    try:
        secrets = settings.load_secrets()
        report["jira_token"] = "set"
        if "jira" in report and cfg.jira.cloud and not secrets.jira_email:
            problems.append(f"{cfg.jira.url} is Atlassian Cloud: add JIRA_EMAIL to {settings.secrets_path()}")
    except settings.SettingsError as e:
        problems.append(str(e))
    if settings.db_path().exists():
        try:
            conn = db.connect(settings.db_path())
            report["schema_version"] = db.version(conn)
            conn.close()
        except (db.SchemaError, OSError) as e:
            problems.append(f"database: {e}")
    report["ok"] = not problems
    return report


SMOKE_SCHEMA = {"type": "object", "properties": {"ok": {"type": "boolean"}}, "required": ["ok"]}


def smoke(runner=subprocess.run) -> list[dict]:
    """Each Gate's Profile runs once, read-only, in an empty directory: does the CLI start, sign in,
    answer, and follow a schema? ADR 0053 asks for this whenever a CLI is updated."""
    mode = settings.read_mode()
    cfg = settings.load_config()
    results = []
    with tempfile.TemporaryDirectory() as d:
        for gate, name in cfg.profiles.model_dump().items():
            r: dict = {"gate": gate, "profile": name}
            try:
                prof, agent = agents.resolve(name, mode)
                r["agent"], r["tested_version"] = agent.cli, agent.tested_version
                try:
                    v = runner([agent.cli, "--version"], capture_output=True, text=True, timeout=60)
                    r["version"] = (v.stdout or v.stderr).strip().splitlines()[0] if (v.stdout or v.stderr) else ""
                except (OSError, subprocess.TimeoutExpired):
                    r["version"] = ""
                reply = agent.run(prof, agents.Request('Answer with {"ok": true} and nothing else.', cwd=Path(d),
                                                       schema=SMOKE_SCHEMA, timeout_s=300), runner=runner)
                r.update(ok=reply.data == {"ok": True}, seconds=round(reply.seconds, 1), cost_usd=reply.cost_usd)
            except (agents.AgentError, settings.SettingsError) as e:
                r.update(ok=False, error=str(e))
            results.append(r)
    return results


def _print(r: dict) -> None:
    print(f"mode: {r['mode'] or 'none'}")
    print(f"config: {r['config']}")
    if "jira" in r:
        j = r["jira"]
        print(f"  jira: {j['url']} · project {j['project']} · label {j['label']} · {j['transport']}")
        print("  profiles: " + ", ".join(f"{g} {p}" for g, p in r["profiles"].items()))
        for p in r["projects"]:
            print(f"  project {p['name']}: {p['path']}{'' if p['found'] else ' (not found)'}")
    print(f"secrets: {r['secrets']}{' (JIRA_TOKEN set)' if r.get('jira_token') else ''}")
    v = r.get("schema_version")
    print(f"database: {r['database']}" + (f" (schema {v})" if v else " (created by the first Run)"))
    if r["ok"]:
        print("ok")
    else:
        print("problems:")
        for p in r["problems"]:
            print(f"  - {p}")


def enqueue(a: argparse.Namespace) -> int:
    cfg = settings.load_config()
    if a.project not in {p.name for p in cfg.projects}:
        raise settings.SettingsError(f"no Active Project {a.project!r} in {settings.config_path()}")
    def read(f: str | None) -> str:
        return Path(f).read_text(encoding="utf-8") if f else ""

    conn = db.connect(settings.db_path())
    run_id = coder_worker.enqueue(conn, key=a.key, project=a.project, title=a.title,
                                  url=a.url or f"{cfg.jira.url}/browse/{a.key}",
                                  description=read(a.description_file), acceptance_criteria=read(a.ac_file))
    print(f"Run {run_id} queued for {a.key} on agent/{a.key}")
    return 0


def runs() -> int:
    path = settings.db_path()
    if not path.exists():
        print("no Runs yet")
        return 0
    conn = db.connect(path)
    for r in db.runs(conn):
        note = r["commit_sha"][:10] if r["commit_sha"] else (r["blocked_reason"] or "")
        print(f"{r['id']:>4}  {r['ticket_key']:12} {r['state']:9} {r['gate']:15} grill {r['grill_rounds']}/3  "
              f"fix {r['fix_attempts']}/2  {note.splitlines()[0] if note else ''}")
    return 0


def worker(a: argparse.Namespace) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(name)s %(message)s")
    w = coder_worker.open_worker()
    try:
        w.lock(settings.state_dir() / "worker.lock")
        if a.once:
            w.recover()
            while w.step() is not None:
                pass
            notify.flush(w.conn, w.deps.mode)
        else:
            w.forever()
    finally:
        w.close()
    return 0


def ui(a: argparse.Namespace) -> int:
    """Streamlit on localhost only: WSL2 forwards it to Windows' browser, and nobody else sees it."""
    try:
        import streamlit  # noqa: F401
    except ImportError:
        raise settings.SettingsError("Streamlit is not installed: run it with the ui extra, "
                                     "`uv run --directory ai --package umbra-orchestrator --extra ui "
                                     "umbra-orchestrator ui`") from None
    app = Path(__file__).with_name("ui") / "app.py"
    return subprocess.call([sys.executable, "-m", "streamlit", "run", str(app), "--server.address", "127.0.0.1",
                            "--server.port", str(a.port), "--server.headless", "true",
                            "--browser.gatherUsageStats", "false", "--client.toolbarMode", "minimal"])


def scout(a: argparse.Namespace) -> int:
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(name)s %(message)s")
    settings.read_mode()
    s = scout_mod.open_scout()
    try:
        if not (a.once or a.dry_run):
            s.lock(settings.state_dir() / "scout.lock")
            s.forever()
            return 0
        print(f"JQL: {scout_mod.jql(s.config.jira)}")
        print(f"as: {s.jira.me().display_name}")
        r = s.cycle(dry_run=a.dry_run)
    finally:
        s.close()
    for title, items in (("would claim" if a.dry_run else "claimed", r.claimed), ("left for the team", r.skipped),
                         ("cancelled", r.cancelled), ("flagged", r.flagged)):
        for line in items:
            print(f"{title}: {line}")
    if not (r.claimed or r.skipped or r.cancelled or r.flagged):
        print("nothing to do")
    return 0


def write_units(a: argparse.Namespace) -> int:
    for p in units.write():
        print(f"wrote {p}")
    names = " ".join(f"umbra-orchestrator-{n}" for n in units.SERVICES)
    print("\nthen:\n  systemctl --user daemon-reload\n"
          f"  systemctl --user enable --now {names}\n"
          "  journalctl --user -fu umbra-orchestrator-worker     # what it is doing\n"
          "Under WSL2, systemd must be on: [boot] systemd=true in /etc/wsl.conf, then `wsl --shutdown`.")
    return 0


def retry(a: argparse.Namespace) -> int:
    w = coder_worker.open_worker()
    try:
        w.retry(a.run)
    finally:
        w.close()
    print(f"Run {a.run} queued again; the worker continues it from where it failed")
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(prog="umbra-orchestrator", description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="command", required=True)
    c = sub.add_parser("check", help="read the Mode, settings and secrets; list what is missing")
    c.add_argument("--json", action="store_true", help="machine-readable output")
    sm = sub.add_parser("smoke", help="run each Gate's Agent once (uses your accounts)")
    sm.add_argument("--json", action="store_true", help="machine-readable output")
    e = sub.add_parser("enqueue", help="queue a Run for a Ticket by hand, as the Scout will")
    e.add_argument("key", help="the JIRA key, e.g. PROJ-123")
    e.add_argument("--project", required=True, help="the Active Project it changes")
    e.add_argument("--title", required=True)
    e.add_argument("--url", help="default: <jira.url>/browse/<key>")
    e.add_argument("--description-file", metavar="FILE")
    e.add_argument("--ac-file", metavar="FILE", help="the Acceptance Criteria; without them, the Grill Session asks")
    wk = sub.add_parser("worker", help="run the Coder: one Run at a time, resuming answered ones")
    wk.add_argument("--once", action="store_true", help="work until nothing is left to do, then exit")
    sub.add_parser("runs", help="list the Runs")
    u = sub.add_parser("ui", help="the inbox, Grill Session and Plan Approval in the browser (Streamlit)")
    u.add_argument("--port", type=int, default=8501)
    sc = sub.add_parser("scout", help="Claim matching Tickets from JIRA and watch the Claimed ones")
    sc.add_argument("--once", action="store_true", help="one cycle, then exit")
    sc.add_argument("--dry-run", action="store_true", help="search and match only: no Claim, no write")
    sub.add_parser("units", help="write the systemd --user units for the worker, the Scout and the UI")
    rt = sub.add_parser("retry", help="queue a Run Blocked by an error again")
    rt.add_argument("run", type=int)
    try:
        a = ap.parse_args(argv)
    except SystemExit as e:
        return int(e.code or 0)
    try:
        if a.command == "enqueue":
            return enqueue(a)
        if a.command == "runs":
            return runs()
        if a.command == "worker":
            return worker(a)
        if a.command == "retry":
            return retry(a)
        if a.command == "ui":
            return ui(a)
        if a.command == "scout":
            return scout(a)
        if a.command == "units":
            return write_units(a)
    except (settings.SettingsError, db.StateError, db.SchemaError, lock.Busy, JiraError) as err:
        print(f"umbra-orchestrator: {err}", file=sys.stderr)
        return 1
    if a.command == "check":
        r = check()
        print(json.dumps(r, indent=2)) if a.json else _print(r)
        return 0 if r["ok"] else 1
    if a.command == "smoke":
        try:
            results = smoke()
        except settings.SettingsError as e:
            print(f"umbra-orchestrator: {e}", file=sys.stderr)
            return 1
        if a.json:
            print(json.dumps(results, indent=2))
        for r in [] if a.json else results:
            tested = r.get("tested_version", "")
            drift = "" if not tested or tested in r.get("version", "") else f"; tested with {tested}"
            status = f"ok in {r['seconds']} s" if r["ok"] else f"FAIL: {r.get('error', 'wrong answer')}"
            print(f"{r['gate']:15} {r['profile']:10} {r.get('agent', '-'):8} {r.get('version', '')}{drift}  {status}")
        return 0 if all(r["ok"] for r in results) else 1
    return 2


if __name__ == "__main__":
    sys.exit(main())
