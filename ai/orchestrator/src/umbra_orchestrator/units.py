"""systemd --user units for the worker, the Scout and the UI (plan §4, M3.5).

`umbra-orchestrator units` writes them to ~/.config/systemd/user with this shell's PATH, so the
Agent CLIs, node and powershell.exe (WSL interop) are found as they are here. Under WSL2,
systemd must be on: `[boot] systemd=true` in /etc/wsl.conf, then `wsl --shutdown`.
"""
from __future__ import annotations

import os
import shutil
from pathlib import Path

from . import settings
from .agents.profiles import AI_ROOT

SERVICES = {
    "worker": ("the Coder's worker: one Run at a time", "worker", False),
    "scout": ("the Scout: Claims Tickets from JIRA", "scout", False),
    "ui": (f"the inbox on http://localhost:{settings.UI_PORT}", "ui", True),
}


def unit_dir() -> Path:
    return settings.config_dir().parent / "systemd" / "user"


def unit(name: str, uv: str, path: str) -> str:
    what, cmd, ui_extra = SERVICES[name]
    env = [f"Environment=PATH={path}"]
    env += [f"Environment={k}={os.environ[k]}" for k in ("XDG_CONFIG_HOME", "XDG_STATE_HOME") if os.environ.get(k)]
    extra = " --extra ui" if ui_extra else ""
    return "\n".join([
        "# Written by `umbra-orchestrator units`; run it again after moving the checkout.",
        "[Unit]",
        f"Description=Umbra Orchestrator: {what}",
        "After=network-online.target",
        "",
        "[Service]",
        "Type=simple",
        f"WorkingDirectory={AI_ROOT}",
        *env,
        f"ExecStart={uv} run --frozen --package umbra-orchestrator{extra} umbra-orchestrator {cmd}",
        "Restart=on-failure",
        "RestartSec=30",
        "",
        "[Install]",
        "WantedBy=default.target",
        "",
    ])


def write(target: Path | None = None) -> list[Path]:
    uv = shutil.which("uv")
    if uv is None:
        raise settings.SettingsError("uv is not on PATH: the units run the Orchestrator with it")
    target = target or unit_dir()
    target.mkdir(parents=True, exist_ok=True)
    written = []
    for name in SERVICES:
        p = target / f"umbra-orchestrator-{name}.service"
        p.write_text(unit(name, uv, os.environ.get("PATH", "")), encoding="utf-8")
        written.append(p)
    return written
