"""The environment's Mode, as Umbra records it (ADR 0055): one line, personal or work, in Umbra's
state directory, $XDG_STATE_HOME/umbra/mode (else ~/.local/state/umbra/mode), or
%LOCALAPPDATA%\\umbra\\mode on Windows. Only `umbra mode set` changes it; nothing here writes it,
and UM_MODE no longer overrides it. Stdlib only.
"""
import os

MODES = ("personal", "work")


def path():
    if os.name == "nt" and os.environ.get("LOCALAPPDATA"):
        return os.path.join(os.environ["LOCALAPPDATA"], "umbra", "mode")
    state = os.environ.get("XDG_STATE_HOME") or os.path.join(os.path.expanduser("~"), ".local", "state")
    return os.path.join(state, "umbra", "mode")


def read():
    """The recorded Mode, or "" when the environment has none. A file with anything else raises."""
    try:
        with open(path(), encoding="utf-8") as f:
            m = f.read().strip()
    except FileNotFoundError:
        return ""
    if m not in MODES:
        raise ValueError(f"{path()} holds {m!r}, not personal or work: run `umbra mode set personal|work`")
    return m


def require(prog, *allowed):
    """The recorded Mode when it is one of allowed (any Mode when none is given); else SystemExit
    with a message, prefixed with prog, that says how to set or change it."""
    try:
        m = read()
    except ValueError as e:
        raise SystemExit(f"{prog}: {e}")
    if not m:
        raise SystemExit(f"{prog}: this environment has no Mode: run `umbra mode set personal|work` (ADR 0055)")
    if allowed and m not in allowed:
        raise SystemExit(f"{prog}: not available in {m} Mode; the Mode changes only with "
                         f"`umbra mode set {allowed[0]}`, which shows what changes first (ADR 0055)")
    return m
