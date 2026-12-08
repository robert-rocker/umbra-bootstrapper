"""One process of a kind per environment: one worker, one Scout (ADR 0054)."""
from __future__ import annotations

import fcntl
import os
from pathlib import Path
from typing import IO


class Busy(Exception):
    """Another process holds the lock."""


def acquire(path: Path, what: str) -> IO[str]:
    """Held until the returned file is closed or the process ends."""
    path.parent.mkdir(parents=True, exist_ok=True)
    f = open(path, "w")  # noqa: SIM115 — held for the process's life
    try:
        fcntl.flock(f, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        f.close()
        raise Busy(f"another {what} is running ({path})") from None
    f.write(str(os.getpid()))
    f.flush()
    return f
