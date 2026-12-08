"""Git for one Run: a worktree of the Active Project's clone on agent/<KEY>, and the local commit.

The clone is the operator's own; the Coder never touches its working tree, only adds a worktree
and a branch. v1 ends with a local commit: nothing here pushes.
"""
from __future__ import annotations

import subprocess
from pathlib import Path

from ..agents.base import Runner


class GitError(Exception):
    """A git command failed; the message has its last lines."""


def git(repo: Path, *args: str, runner: Runner = subprocess.run, stdin: str | None = None,
        timeout: int = 300, check: bool = True) -> subprocess.CompletedProcess:
    try:
        p = runner(["git", "-C", str(repo), *args], input=stdin, capture_output=True, text=True, timeout=timeout)
    except subprocess.TimeoutExpired:
        raise GitError(f"git {' '.join(args)} timed out after {timeout} s") from None
    if check and p.returncode != 0:
        tail = (p.stderr or p.stdout or "").strip().splitlines()[-3:]
        raise GitError(f"git {' '.join(args)} failed in {repo}: {' / '.join(tail) or f'exit {p.returncode}'}")
    return p


def _out(repo: Path, *args: str, runner: Runner = subprocess.run) -> str:
    return git(repo, *args, runner=runner).stdout.strip()


def base_ref(clone: Path, runner: Runner = subprocess.run) -> str:
    """What a new branch starts from: origin's default branch after a fetch, or HEAD when the
    clone has no origin. A failed fetch stops the Run: a plan made on stale code is wasted."""
    remotes = _out(clone, "remote", runner=runner).split()
    if "origin" not in remotes:
        return "HEAD"
    git(clone, "fetch", "--quiet", "origin", runner=runner, timeout=180)
    if git(clone, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/HEAD", runner=runner,
           check=False).returncode != 0:
        raise GitError(f"{clone}: origin has no default branch here; run `git remote set-head origin --auto` there")
    return "refs/remotes/origin/HEAD"


def create(clone: Path, path: Path, branch: str, runner: Runner = subprocess.run) -> str:
    """Add the worktree and return the commit it starts from. A worktree this Run already made
    (the worker stopped right after) is reused; a branch left by an earlier Run is not."""
    if not (clone / ".git").exists():
        raise GitError(f"{clone} is not a git clone")
    if path.exists():
        if _out(path, "rev-parse", "--abbrev-ref", "HEAD", runner=runner) == branch:
            return _out(path, "rev-parse", "HEAD", runner=runner)
        raise GitError(f"{path} exists and is not on {branch}")
    base = base_ref(clone, runner)
    if git(clone, "rev-parse", "--verify", "--quiet", f"refs/heads/{branch}", runner=runner,
           check=False).returncode == 0:
        raise GitError(f"branch {branch} already exists in {clone}, from an earlier Run: "
                       f"delete or rename it, then retry")
    path.parent.mkdir(parents=True, exist_ok=True)
    git(clone, "worktree", "add", "--quiet", "-b", branch, str(path), base, runner=runner)
    return _out(path, "rev-parse", "HEAD", runner=runner)


def remove(clone: Path, path: Path, runner: Runner = subprocess.run) -> None:
    """Remove the worktree; the branch, and any commit on it, stays."""
    if path.exists():
        git(clone, "worktree", "remove", "--force", str(path), runner=runner)
    else:
        git(clone, "worktree", "prune", runner=runner)


def head(path: Path, runner: Runner = subprocess.run) -> str:
    return _out(path, "rev-parse", "HEAD", runner=runner)


def changes(path: Path, runner: Runner = subprocess.run) -> list[str]:
    """`git status --porcelain` lines: what a commit would hold."""
    return [ln for ln in git(path, "status", "--porcelain", runner=runner).stdout.splitlines() if ln.strip()]


def commit(path: Path, message: str, runner: Runner = subprocess.run) -> str:
    """Everything in the worktree, as one commit with the operator's own git identity. The
    repository's hooks run: a hook that fails stops the Run like a failed check."""
    git(path, "add", "--all", runner=runner)
    git(path, "commit", "--quiet", "--file=-", runner=runner, stdin=message, timeout=900)
    return head(path, runner)
