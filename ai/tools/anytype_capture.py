#!/usr/bin/env python3
"""Quick capture into AnyType (refocus Phase 1, step 5): one line becomes a Task, or a parked Idea
when it starts with "idea:". @Tag links it to a Project: the one whose Capture tag, or whose name
without spaces, is Tag (case ignored). An unknown @tag stays in the title and is reported; no
project is ever created. Bound to a hotkey; see docs/plans/refocus.md.

  python3 -I tools/anytype_capture.py "Draft the cache chapter @Thesis"   # from a shell or a script
  python3 -I tools/anytype_capture.py --prompt                 # asks for the line (the hotkey's window)

A hotkey should not depend on where the clone lives: link the script once,
  ln -sf "$PWD/tools/anytype_capture.py" ~/.local/bin/anytype-capture
and bind  python3 -I $HOME/.local/bin/anytype-capture --prompt

The key comes from ANYTYPE_API_KEY, or else the first line of ~/.config/umbra/anytype-key (a hotkey
does not load your shell's environment). When AnyType is not running, the line goes to the outbox
~/.local/state/umbra/capture-outbox.txt, and the next capture that reaches AnyType sends it first.
Nothing typed is ever dropped. Stdlib only; reuses anytype_setup's client.
"""
import argparse
import os
import re
import socket
import sys
import time
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))  # -I leaves the script's dir out; a symlink is followed
import anytype_setup as at  # noqa: E402
import umbra_mode  # noqa: E402

CONFIG = os.path.join(os.environ.get("XDG_CONFIG_HOME") or os.path.expanduser("~/.config"), "umbra", "anytype-key")
OUTBOX = os.path.join(os.environ.get("XDG_STATE_HOME") or os.path.expanduser("~/.local/state"),
                      "umbra", "capture-outbox.txt")


def api_key():
    key = os.environ.get("ANYTYPE_API_KEY", "").strip()
    if not key and os.path.isfile(CONFIG):
        with open(CONFIG, encoding="utf-8") as f:
            key = f.readline().strip()
    return key


TAG = re.compile(r"(?<!\S)@([\w-]+)")


def norm(s):
    return re.sub(r"[^a-z0-9]", "", (s or "").lower())


def parse(line, projects):
    """Split a line into (title, project ids, unknown tags). Known @tags leave the title."""
    ids, unknown = [], []

    def sub(m):
        hit = projects.get(norm(m.group(1)))
        if hit:
            ids.append(hit)
            return ""
        unknown.append("@" + m.group(1))
        return m.group(0)
    title = re.sub(r"\s{2,}", " ", TAG.sub(sub, line)).strip()
    return title, ids, unknown


def body(line, keys, projects=None):
    """The object for one captured line: an Idea (parked) for "idea: …", else a Task. A capture
    carries no Task size, so it shows in the Inbox view until it is triaged."""
    note = f"↳ {socket.gethostname()} · {time.strftime('%Y-%m-%d %H:%M')}"
    idea = line.lower().startswith("idea:")
    title, ids, unknown = parse(line[5:].strip() if idea else line, projects or {})
    props = {}
    if ids:
        props[keys.get("Linked projects", "linked_projects")] = ids
    if idea:
        props[keys.get("Idea status", "idea_status")] = "Parked"
    out = {"type": "idea" if idea else "task", "name": title or line, "markdown": note}
    if props:
        out["properties"] = props
    return out, unknown


def project_index(c, base, keys):
    """normalized Capture tag or name -> project id."""
    tag_key = keys.get("Capture tag", "capture_tag")
    d = c.call("POST", base + "/search", {"type": "project", "fields": ["name", tag_key]}, params={"limit": 1000})
    out = {}
    for r in d.get("data", []) if isinstance(d, dict) else []:
        for k in (r.get("name"), r.get(tag_key) or (r.get("properties") or {}).get(tag_key)):
            if norm(k):
                out.setdefault(norm(k), r.get("id"))
    return out


def outbox_read():
    if not os.path.isfile(OUTBOX):
        return []
    with open(OUTBOX, encoding="utf-8") as f:
        return [line.rstrip("\n") for line in f if line.strip()]


def outbox_write(lines):
    os.makedirs(os.path.dirname(OUTBOX), exist_ok=True)
    tmp = OUTBOX + ".tmp"
    with open(tmp, "w", encoding="utf-8") as f:
        f.writelines(line + "\n" for line in lines)
    os.replace(tmp, OUTBOX)


def send(lines, url, key, space):
    """Send lines in order; returns (the lines that did not go, from the first failure on; unknown tags)."""
    c = at.Client(url, key, apply=True)
    sid, _ = at.resolve_space(c, space)
    base = f"/v2/spaces/{sid}"
    keys = {}
    for p in c.rows(base + "/properties"):
        keys[p.get("name")] = p.get("key")
        if norm(p.get("key")) == "linkedprojects":  # AnyType's own field, whatever its display name
            keys["Linked projects"] = p.get("key")
    projects = project_index(c, base, keys) if any(TAG.search(x) for x in lines) else {}
    unknown = []
    for i, line in enumerate(lines):
        obj, miss = body(line, keys, projects)
        try:
            c.call("POST", base + "/objects", obj, write=True)
        except (at.ApiError, OSError):
            return lines[i:], unknown
        unknown += miss
    return [], unknown


def main(argv=None):
    ap = argparse.ArgumentParser(description="Quick capture into AnyType")
    ap.add_argument("text", nargs="*", help="the line to capture")
    ap.add_argument("--prompt", action="store_true", help="ask for the line, then close")
    ap.add_argument("--space", help="space name or id (when the key sees several)")
    ap.add_argument("--url", default=os.environ.get("ANYTYPE_URL", "http://127.0.0.1:31009"))
    a = ap.parse_args(argv)
    line = " ".join(a.text).strip()
    try:  # the space is a personal account: never in work Mode (ADR 0007, 0055); checked before asking
        umbra_mode.require("anytype-capture", "personal")
    except SystemExit as e:
        print(f"{e}{f'; not captured: {line}' if line else ''}", file=sys.stderr)
        return 2
    if a.prompt:
        try:
            line = input("Capture (idea: … parks an idea) › ").strip()
        except (EOFError, KeyboardInterrupt):
            return 130
    if not line:
        return 0 if a.prompt else 2
    queue = outbox_read() + [line]
    key = api_key()
    unknown = []
    if not key:
        left = queue
        why = f"no key: set ANYTYPE_API_KEY or write it to {CONFIG}"
    else:
        try:
            left, unknown = send(queue, a.url, key, a.space)
            why = "AnyType did not take it (is the desktop app running?)"
        except (at.ApiError, OSError, urllib.error.URLError, SystemExit):
            left = queue
            why = "AnyType is not reachable (is the desktop app running?)"
    outbox_write(left)
    if not left:
        print(f"✓ captured{f' (+{len(queue) - 1} from the outbox)' if len(queue) > 1 else ''}")
        if unknown:  # captured anyway; the tag stays in the title so nothing is lost
            print(f"⚠ no project matches {', '.join(sorted(set(unknown)))}: left in the title. "
                  "Set the project's Capture tag, then fix the task in the Inbox.")
            if a.prompt:
                try:
                    input("Enter to close")
                except (EOFError, KeyboardInterrupt):
                    pass
            return 0
        if a.prompt:
            time.sleep(0.6)
        return 0
    print(f"⚠ {why}. Kept in the outbox ({len(left)} waiting): {OUTBOX}")
    if a.prompt:
        try:
            input("Enter to close")
        except (EOFError, KeyboardInterrupt):
            pass
    return 1


if __name__ == "__main__":
    sys.exit(main())
