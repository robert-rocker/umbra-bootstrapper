"""Attention Events beyond the inbox (plan §4): a Windows toast in work Mode, an AnyType Task in
personal Mode, which the Reminder Bridge carries to phone and PC.

The worker sends each event once, after each step, and stamps `notified_at`. A notification that
cannot be sent (no WSL, AnyType closed) is not retried: the inbox still has the event, and the
AnyType capture keeps its own outbox.
"""
from __future__ import annotations

import base64
import logging
import os
import shutil
import sqlite3
import subprocess
import sys
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr

from . import settings
from .agents.base import Runner
from .state import db

log = logging.getLogger("umbra.notify")
POWERSHELL = "/mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe"
# PowerShell's own AppUserModelID: a toast needs a registered app, and this one always is.
APP_ID = r"{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe"
CAPTURE = Path(__file__).resolve().parents[3] / "tools" / "anytype_capture.py"  # ai/tools
TITLES = {"grill_session": "Questions to answer", "plan_approval": "Plan to approve", "blocked": "Run blocked",
          "ticket_changed": "Ticket changed", "done": "Committed"}


def run_url(run_id: int) -> str:
    return f"http://localhost:{settings.UI_PORT}/?run={run_id}"


def in_wsl() -> bool:
    if os.environ.get("WSL_DISTRO_NAME"):
        return True
    try:
        return "microsoft" in Path("/proc/version").read_text().lower()
    except OSError:
        return False


def toast_script(title: str, body: str, url: str) -> str:
    xml = (f"<toast activationType=\"protocol\" launch={quoteattr(url)}><visual><binding template=\"ToastGeneric\">"
           f"<text>{escape(title)}</text><text>{escape(body)}</text></binding></visual></toast>")
    return (
        "[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime]"
        " > $null\n"
        "[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType = WindowsRuntime] > $null\n"
        "$x = New-Object Windows.Data.Xml.Dom.XmlDocument\n"
        f"$x.LoadXml('{xml.replace(chr(39), chr(39) * 2)}')\n"
        f"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{APP_ID}')"
        ".Show([Windows.UI.Notifications.ToastNotification]::new($x))\n")


def toast_argv(title: str, body: str, url: str) -> list[str] | None:
    """powershell.exe with the script UTF-16 and base64 encoded: no quoting reaches a shell."""
    exe = shutil.which("powershell.exe") or (POWERSHELL if Path(POWERSHELL).exists() else None)
    if exe is None:
        return None
    encoded = base64.b64encode(toast_script(title, body, url).encode("utf-16-le")).decode()
    return [exe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", encoded]


def send(mode: str, event: sqlite3.Row, ticket_key: str, runner: Runner = subprocess.run) -> bool:
    title = f"{ticket_key} · {TITLES.get(event['kind'], event['kind'])}"
    url = run_url(event["run_id"])
    if mode == "work":
        argv = toast_argv(title, event["message"], url) if in_wsl() else None
        if argv is None and shutil.which("notify-send"):  # a Linux desktop
            argv = ["notify-send", "--app-name=Umbra", title, f"{event['message']}\n{url}"]
        if argv is None:
            return False
    else:
        line = f"Umbra: {event['message']} {url}".replace("@", " at ")  # @ would link an AnyType Project
        argv = [sys.executable, "-I", str(CAPTURE), line]
    try:
        p = runner(argv, capture_output=True, text=True, timeout=60)
    except (OSError, subprocess.TimeoutExpired) as e:
        log.warning("notification for event %s failed: %s", event["id"], e)
        return False
    if p.returncode != 0:
        log.warning("notification for event %s failed: %s", event["id"], (p.stderr or p.stdout).strip()[-200:])
    return p.returncode == 0


def flush(conn: sqlite3.Connection, mode: str, runner: Runner = subprocess.run) -> int:
    """Send every event not yet notified; each is stamped whether or not it could be sent."""
    rows = conn.execute("""SELECT e.*, runs.ticket_key FROM attention_events e JOIN runs ON runs.id = e.run_id
                           WHERE e.notified_at IS NULL ORDER BY e.id""").fetchall()
    sent = 0
    for e in rows:
        sent += send(mode, e, e["ticket_key"], runner)
        conn.execute("UPDATE attention_events SET notified_at = ? WHERE id = ?", (db.now(), e["id"]))
    return sent
