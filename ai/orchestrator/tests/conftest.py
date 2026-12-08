import os
import shutil
import subprocess
from pathlib import Path

import pytest

from umbra_orchestrator import settings
from umbra_orchestrator.agents import Reply
from umbra_orchestrator.coder import graph as coder
from umbra_orchestrator.coder.worker import Worker
from umbra_orchestrator.state import db

EXAMPLE = Path(__file__).resolve().parents[1] / "orchestrator.example.toml"


@pytest.fixture
def env(tmp_path, monkeypatch):
    """A fresh home: XDG config and state dirs under tmp_path, no Mode, no config, no secrets."""
    home = tmp_path / "home"
    (home / ".config" / "umbra").mkdir(parents=True)
    (home / ".local" / "state" / "umbra").mkdir(parents=True)
    monkeypatch.setenv("HOME", str(home))
    monkeypatch.setenv("XDG_CONFIG_HOME", str(home / ".config"))
    monkeypatch.setenv("XDG_STATE_HOME", str(home / ".local" / "state"))
    monkeypatch.delenv("UM_MODE", raising=False)
    monkeypatch.delenv("JIRA_TOKEN", raising=False)

    class Env:
        root = home
        config = home / ".config" / "umbra"
        state = home / ".local" / "state" / "umbra"

        def mode(self, value):
            (self.state / "mode").write_text(value + "\n")

        def config_file(self, text=None):
            p = self.config / "orchestrator.toml"
            if text is None:
                shutil.copy(EXAMPLE, p)
            else:
                p.write_text(text)
            return p

        def secrets(self, text, perm=0o600):
            p = self.config / "secrets.env"
            p.write_text(text)
            os.chmod(p, perm)
            return p

    return Env()


# --- the Coder over a real clone, with fake Agents ---------------------------------------------

def git(cwd, *args):
    return subprocess.run(["git", "-C", str(cwd), *args], check=True, capture_output=True, text=True).stdout.strip()


@pytest.fixture
def clone(tmp_path):
    """The operator's clone of a repo with an origin, as on the work machine."""
    src = tmp_path / "src"
    src.mkdir()
    git(src, "init", "-q", "-b", "main")
    (src / "README.md").write_text("web\n")
    git(src, "add", ".")
    git(src, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "init")
    git(tmp_path, "clone", "-q", "--bare", str(src), str(tmp_path / "origin.git"))
    c = tmp_path / "web"
    git(tmp_path, "clone", "-q", str(tmp_path / "origin.git"), str(c))
    git(c, "config", "user.name", "Operator")
    git(c, "config", "user.email", "operator@example.com")
    return c


class Agents:
    """Fake Agents, scripted per Gate. Verification's `edits` run in the worktree, like an Agent."""

    def __init__(self):
        self.calls = []
        self.identify = []  # answers in order; then: enough context
        self.plans = []
        self.edits = []  # callables(cwd); then: write feature.txt

    def __call__(self, key, req):
        self.calls.append((key, req))
        if key == "identification":
            data = self.identify.pop(0) if self.identify else {"summary": "touches src/", "questions": []}
        elif key == "planning":
            data = {"plan": self.plans.pop(0) if self.plans else "1. Add feature.txt"}
        else:
            data = None
            edit = self.edits.pop(0) if self.edits else (lambda cwd: (cwd / "feature.txt").write_text("done\n"))
            if isinstance(edit, BaseException):
                raise edit
            edit(req.cwd)
        return Reply("fake", "ok", data, None, 0.0, [])

    def gates(self):
        return [k for k, _ in self.calls]


@pytest.fixture
def make(tmp_path, clone, env):
    """A worker over a fresh database; make(verify=[...]) to change the Active Project's checks."""
    made = []

    def _make(verify=("test -f feature.txt",), setup=(), agents=None, path=None):
        cfg = settings.Config(jira=settings.Jira(project="PROJ", url="https://jira.example.com"),
                              projects=[settings.Project(name="web", path=clone, setup=list(setup),
                                                         verify=None if verify is None else list(verify))])
        p = path or tmp_path / "o.sqlite3"
        deps = coder.Deps(conn=db.connect(p), config=cfg, mode="work", worktrees=tmp_path / "wt",
                          ask=agents or Agents())
        w = Worker(deps, p)
        made.append(w)
        return w

    yield _make
    for w in made:
        w.close()
