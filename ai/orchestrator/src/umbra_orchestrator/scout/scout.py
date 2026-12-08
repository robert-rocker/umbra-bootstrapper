"""The Scout: Claims matching Tickets and watches the ones it Claimed (plan §4).

Every cycle:
1. Search `project = P AND status = S AND assignee is EMPTY AND labels = L`.
2. For each Ticket that matches an Active Project: assign it to the operator, queue its Run, and
   comment "Claimed by <display name> with Umbra". A Ticket that matches none is left for the team.
3. Re-read the Tickets of active Runs:
   - reassigned to someone else, or closed: the Run is cancelled, its worktree removed, the branch kept;
   - description or Acceptance Criteria edited: the Run is flagged; it goes on with the Claimed text.
   A running Run is left to the next cycle: the worker owns it until it pauses.
Nothing else is written to JIRA, ever, in v1.
"""
from __future__ import annotations

import logging
import sqlite3
import time
from dataclasses import dataclass, field
from pathlib import Path

from .. import lock, settings
from ..coder import worktree
from ..coder.worker import enqueue
from ..state import db
from . import match
from .jira import Issue, Jira, JiraError

log = logging.getLogger("umbra.scout")
CLAIM_COMMENT = "Claimed by {name} with Umbra"


@dataclass
class Report:
    claimed: list[str] = field(default_factory=list)  # "PROJ-1 → web (cart, checkout)"
    skipped: list[str] = field(default_factory=list)  # left for the team, and why
    cancelled: list[str] = field(default_factory=list)
    flagged: list[str] = field(default_factory=list)


def jql(cfg: settings.Jira) -> str:
    q = lambda v: '"' + v.replace('"', '\\"') + '"'  # noqa: E731
    return (f"project = {q(cfg.project)} AND status = {q(cfg.status)} AND assignee is EMPTY "
            f"AND labels = {q(cfg.label)} ORDER BY created ASC")


class Scout:
    def __init__(self, conn: sqlite3.Connection, config: settings.Config, jira: Jira):
        self.conn, self.config, self.jira = conn, config, jira
        self._lock_file = None

    def lock(self, path: Path) -> None:
        self._lock_file = lock.acquire(path, "Scout")

    def close(self) -> None:
        self.jira.close()
        self.conn.close()
        if self._lock_file:
            self._lock_file.close()

    def cycle(self, dry_run: bool = False) -> Report:
        r = Report()
        self.claim(r, dry_run)
        if not dry_run:
            self.watch(r)
        return r

    # --- Claims ----------------------------------------------------------------------------

    def claim(self, r: Report, dry_run: bool) -> None:
        for issue in self.jira.search(jql(self.config.jira)):
            if self.conn.execute("SELECT 1 FROM runs WHERE ticket_key = ? AND state IN ('queued', 'running', "
                                 "'waiting')", (issue.key,)).fetchone():
                continue  # Claimed a moment ago; JIRA's search has not caught up
            m = match.best_project(issue, self.config.projects)
            if m is None:
                r.skipped.append(f"{issue.key}: matches no Active Project")
                continue
            line = f"{issue.key} → {m.project.name} ({', '.join(m.terms)})"
            if dry_run:
                r.claimed.append(line)
                continue
            try:
                self.jira.assign_to_me(issue.key)
            except JiraError as e:
                r.skipped.append(f"{issue.key}: could not assign it: {e}")
                continue
            ac, source = match.acceptance_criteria(issue)
            run_id = enqueue(self.conn, key=issue.key, project=m.project.name, title=issue.title,
                             url=self.jira.browse_url(issue.key), description=issue.description,
                             acceptance_criteria=ac, ac_source=source)
            try:
                self.jira.comment(issue.key, CLAIM_COMMENT.format(name=self.jira.me().display_name))
            except JiraError as e:  # the Claim stands: the Ticket is assigned and the Run queued
                log.warning("%s: Claimed, but the comment failed: %s", issue.key, e)
            log.info("Claimed %s: Run %s", line, run_id)
            r.claimed.append(line)

    # --- watching Claimed Tickets ----------------------------------------------------------

    def watch(self, r: Report) -> None:
        active = {row["ticket_key"]: row for row in db.runs(self.conn, ("queued", "running", "waiting"))}
        if not active:
            return
        found: dict[str, Issue] = {}
        keys = sorted(active)
        for i in range(0, len(keys), 50):
            found.update({x.key: x for x in self.jira.search(f"key in ({', '.join(keys[i:i + 50])})")})
        me = self.jira.me()
        for key, run in active.items():
            issue = found.get(key)
            if issue is None:
                self.cancel(run, "the Ticket is no longer found in JIRA (deleted or moved)", r)
            elif issue.done:
                self.cancel(run, f"the Ticket was closed ({issue.status})", r)
            elif issue.assignee != me.id:
                self.cancel(run, f"the Ticket was reassigned to {issue.assignee_name or 'nobody'}", r)
            else:
                self.check_edits(run, issue, r)

    def cancel(self, run: sqlite3.Row, reason: str, r: Report) -> None:
        if run["state"] == "running":
            return  # the worker owns it; next cycle
        if not db.transition(self.conn, run["id"], ("queued", "waiting"), "cancelled", blocked_reason=reason,
                             worktree=None):
            return
        if run["worktree"]:
            project = next((p for p in self.config.projects
                            if p.name == db.get_ticket(self.conn, run["ticket_key"])["project"]), None)
            if project:
                try:
                    worktree.remove(project.path, Path(run["worktree"]))
                except worktree.GitError as e:
                    log.warning("%s: could not remove the worktree: %s", run["ticket_key"], e)
        db.add_attention(self.conn, run["id"], "ticket_changed",
                         f"{run['ticket_key']}: {reason}. Run cancelled; branch {run['branch']} kept")
        r.cancelled.append(f"{run['ticket_key']}: {reason}")

    def check_edits(self, run: sqlite3.Row, issue: Issue, r: Report) -> None:
        if run["flagged"]:
            return
        t = db.get_ticket(self.conn, run["ticket_key"])
        ac, _ = match.acceptance_criteria(issue)
        changed = [what for what, old, new in (("description", t["description"], issue.description),
                                               ("Acceptance Criteria", t["acceptance_criteria"], ac))
                   if old.strip() != new.strip()]
        if not changed:
            return
        note = f"{' and '.join(changed)} edited in JIRA after the Claim"
        with db.transaction(self.conn):
            db.set_run(self.conn, run["id"], flagged=note)
            db.add_attention(self.conn, run["id"], "ticket_changed",
                             f"{run['ticket_key']}: {note}; the Run goes on with the Claimed text")
        r.flagged.append(f"{run['ticket_key']}: {note}")

    # --- the loop ----------------------------------------------------------------------------

    def forever(self) -> None:
        while True:
            try:
                rep = self.cycle()
                if rep.claimed or rep.cancelled or rep.flagged:
                    log.info("claimed %d, cancelled %d, flagged %d", len(rep.claimed), len(rep.cancelled),
                             len(rep.flagged))
            except JiraError as e:  # JIRA down or the token expired: say so, try again next cycle
                log.warning("%s", e)
            time.sleep(self.config.jira.poll_minutes * 60)


def open_scout(transport=None) -> Scout:
    cfg = settings.load_config()
    if cfg.jira.transport != "rest":
        raise settings.SettingsError("jira.transport = \"mcp\" is not supported by the Scout in v1: use \"rest\"")
    return Scout(db.connect(settings.db_path()), cfg, Jira(cfg.jira, settings.load_secrets(), transport))
