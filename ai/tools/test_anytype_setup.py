#!/usr/bin/env python3
"""Tests of anytype_setup.py against a fake AnyType local API (no network, stdlib only).

  python3 -I tools/test_anytype_setup.py      # prints "result: N ok, M fallos"
"""
import contextlib
import io
import json
import os
import re
import subprocess
import sys
import tempfile
import threading
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import anytype_capture as capture  # noqa: E402
import anytype_setup as setup  # noqa: E402

KEY = "test-key-never-printed-7f3a"


BUILTIN = {"done": "checkbox", "due_date": "date", "name": "shorttext", "status": "select", "assignee": "objects",
           "tag": "multi_select", "description": "text", "linked_projects": "objects"}


class Fake:
    """Answers the way the real API did on 2026-11-30 (dry runs and the first --apply)."""

    def __init__(self):
        self.props, self.objects, self.log = {}, [], []
        # AnyType's own file-size property, which once captured our "Size"
        self.props["Size"] = {"key": "size_in_bytes", "name": "Size", "format": "number"}
        for n, k in [("Linked Projects", "linked_projects"), ("Due date", "due_date"), ("Done", "done"),
                     ("Assignee", "assignee"), ("Tag", "tag"), ("Description", "description")]:
            self.props[n] = {"key": k, "name": n, "format": BUILTIN[k]}
        # built-in types; Project exists in a fresh space too. Fields are read from GET /types/{key}.
        self.types = {"Task": {"key": "task", "name": "Task", "fields": ["done", "due_date", "assignee", "tag", "description"]},
                      "Page": {"key": "page", "name": "Page", "fields": []},
                      "Project": {"key": "project", "name": "Project", "fields": ["status"]}}
        self.reject = None  # (method, path suffix): answer 400 with issues
        self.hide_fields = False  # GET /types/{key} without field definitions

    def fmt(self, key):
        return BUILTIN.get(key) or next((p["format"] for p in self.props.values() if p["key"] == key), None)

    def bad(self, message, path, hint=""):
        return 400, {"status": 400, "code": "validation_failed", "message": message,
                     "issues": [{"path": path, "message": message, "hint": hint}]}

    def handle(self, method, url, body):
        u = urllib.parse.urlparse(url)
        q = dict(urllib.parse.parse_qsl(u.query))
        path = u.path
        write = method in ("POST", "PATCH", "DELETE") and not path.endswith("/search")
        self.log.append((method, path, q, body, write))
        if self.reject and method == self.reject[0] and path.endswith(self.reject[1]):
            return 400, {"status": 400, "code": "validation_failed", "message": "bad body",
                         "issues": [{"path": "format", "message": "unknown format", "hint": "use one of text, select"}]}
        dry = q.get("dry_run") == "true"
        if path == "/v2/spaces":
            return 200, {"data": [{"id": "sp1", "name": "Personal"}]}
        if path.startswith("/v2/schemas/"):
            return 200, {"example": {"name": "Example", "format": "text"}}
        sub = re.match(r"/v2/spaces/sp1(/.*)", path).group(1)
        if method == "GET" and sub == "/properties":
            return 200, {"data": list(self.props.values())}
        if method == "GET" and sub == "/types":
            return 200, {"data": [{"key": t["key"], "name": t["name"]} for t in self.types.values()]}
        if method == "GET" and sub.startswith("/types/"):
            t = next((t for t in self.types.values() if t["key"] == sub.split("/")[2]), None)
            if not t:
                return 404, {"status": 404, "code": "not_found", "message": sub}
            if self.hide_fields:
                return 200, {"type": {"key": t["key"], "name": t["name"]}}
            return 200, {"type": {"key": t["key"], "name": t["name"], "property_definitions":
                                  [dict({"property": k}, **({"section": "featured"} if k in t.get("featured", []) else {}))
                                   for k in t["fields"]]}}
        if method == "GET" and sub.startswith("/objects/"):
            o = next(o for o in self.objects if o["id"] == sub.split("/")[2])
            if q.get("format") == "md":
                return 200, {"markdown": o.get("markdown", "")}
            return 200, {"object": {"id": o["id"], "views": [{"type": o.get("view", "table")}]}}
        if method == "POST" and sub == "/search":
            hit = self.objects
            if "type" in body:
                hit = [o for o in hit if o["type"] in (body["type"], self.types.get(body["type"], {}).get("key"))]
            f = re.match(r'name = "(.*)"', body.get("filter", ""))
            if f:
                hit = [o for o in hit if o["name"] == f.group(1)]
            rows = []
            for o in hit:
                r = {"id": o["id"], "name": o["name"], "type": o["type"]}
                r.update({k: o.get("properties", {}).get(k) for k in body.get("fields", []) if k != "name"})
                rows.append(r)
            return 200, {"data": rows, "total": len(hit)}
        # validation, as the real API answered
        if method == "POST" and sub == "/types":
            if isinstance(body.get("properties"), list):
                return self.bad("the field list is named property_definitions", "/properties")
            if any("key" in d for d in body.get("property_definitions", [])):
                return self.bad('property "key" is not allowed', "/property_definitions/0/key",
                                "the member that names a property is spelled \"property\"")
            if any(not self.fmt(d.get("property")) for d in body.get("property_definitions", [])):
                return self.bad("unknown property key", "/property_definitions")
        if method == "PATCH" and sub.startswith("/types/"):
            ts = body.get("type_settings", {})
            if isinstance(body.get("properties"), list) or "recommended_properties" not in ts or set(ts) - {
                    "recommended_properties", "recommended_featured_properties"}:
                return self.bad("invalid type patch", "None", "the patch accepts properties and type_settings")
        if method == "POST" and sub == "/objects":
            if body.get("kind") == "template":
                if "name" in body or "markdown" in body or body.get("template_for") not in [t["key"] for t in self.types.values()]:
                    return self.bad("the document failed AnyBlock validation", "/template_for")
            elif set(body) - {"type", "name", "properties", "markdown"} or any(
                    k.replace("_", "").lower() == "iconemoji" for k in (body.get("properties") or {})):
                return self.bad("the document failed AnyBlock validation", "/name", 'property "name" is not allowed')
        if method == "POST" and sub == "/queries":
            if body["type"] not in [t["key"] for t in self.types.values()]:
                return self.bad(f'type "{body["type"]}" not found', "/type")
            fields = next(t["fields"] for t in self.types.values() if t["key"] == body["type"])
            for k in re.findall(r"(\w+) (?:=|IN|<|>)", body.get("filter", "")):
                if k not in fields and k not in ("done", "name"):  # filters see only the type's fields
                    return self.bad(f'unknown property key "{k}"', "/filter")
        if method == "PATCH" and sub.startswith("/objects/"):
            for op in body["ops"]:
                if "groupBy" in op.get("set", {}):
                    return self.bad('unknown view field "groupBy"', "ops[0].set.groupBy", "allowed: group_by, type")
        if method == "POST" and sub.endswith("/templates"):
            return 404, {"message": "404 page not found"}
        if dry:
            return 200, {"dry_run": True}
        if method == "POST" and sub == "/properties":
            k = setup.slug(body["name"])
            self.props[body["name"]] = {"key": k, "name": body["name"], "format": body["format"]}
            return 200, {"property": self.props[body["name"]]}
        if method == "POST" and sub == "/types":
            t = {"key": setup.slug(body["name"]), "name": body["name"],
                 "fields": [d["property"] for d in body["property_definitions"]]}
            self.types[body["name"]] = t
            return 200, {"type": {"key": t["key"], "name": t["name"]}}
        if method == "PATCH" and sub.startswith("/types/"):
            t = next(t for t in self.types.values() if t["key"] == sub.split("/")[2])
            ts = body["type_settings"]  # the lists replace
            t["featured"] = list(ts.get("recommended_featured_properties", t.get("featured", [])))
            t["fields"] = t["featured"] + [k for k in ts["recommended_properties"] if k not in t["featured"]]
            return 200, {"type": {"key": t["key"]}}
        if method == "POST" and sub in ("/queries", "/objects"):
            kind = "set" if sub == "/queries" else ("template" if body.get("kind") == "template" else body["type"])
            name = body.get("name") or body.get("properties", {}).get("name")
            o = {"id": f"o{len(self.objects)}", "name": name, "type": kind, "markdown": body.get("markdown", ""),
                 "properties": dict(body.get("properties") or {})}
            self.objects.append(o)
            return 200, {"object": {"id": o["id"], "name": name}}
        if method == "PATCH" and sub.startswith("/objects/"):
            o = next(o for o in self.objects if o["id"] == sub.split("/")[2])
            op = body["ops"][0]
            if op["op"] == "insert_blocks":
                o["markdown"] += "\n" + op["markdown"]
            else:
                o["view"] = op["set"].get("type", "table")
            return 200, {"etag": "e"}
        return 404, {"status": 404, "code": "not_found", "message": sub}


def serve(fake):
    class H(BaseHTTPRequestHandler):
        def _go(self):
            n = int(self.headers.get("Content-Length") or 0)
            body = json.loads(self.rfile.read(n)) if n else {}
            assert self.headers.get("Authorization") == "Bearer " + KEY
            code, out = fake.handle(self.command, self.path, body)
            raw = json.dumps(out).encode()
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)
        do_GET = do_POST = do_PATCH = _go

        def log_message(self, *a):
            pass
    srv = ThreadingHTTPServer(("127.0.0.1", 0), H)
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv


def run(fake_url, *args):
    out = io.StringIO()
    os.environ["ANYTYPE_API_KEY"] = KEY
    with contextlib.redirect_stdout(out):
        try:
            code = setup.main(list(args) + ["--url", fake_url])
        except SystemExit as e:
            code = e.code
    return code, out.getvalue()


passed = failed = 0


def check(name, cond, detail=""):
    global passed, failed
    if cond:
        passed += 1
        print(f"  ok   {name}")
    else:
        failed += 1
        print(f"  FAIL {name}\n{detail}")


def writes(fake, real_only=False):
    return [e for e in fake.log if e[4] and (not real_only or e[2].get("dry_run") != "true")]


def cap(url, *args, env_key=True):
    out = io.StringIO()
    if env_key:
        os.environ["ANYTYPE_API_KEY"] = KEY
    else:
        os.environ.pop("ANYTYPE_API_KEY", None)
    with contextlib.redirect_stdout(out):
        code = capture.main(list(args) + ["--url", url])
    return code, out.getvalue()


def test_capture():
    fake = Fake()
    srv = serve(fake)
    url = f"http://127.0.0.1:{srv.server_address[1]}"
    run(url, "setup", "--apply")
    with tempfile.TemporaryDirectory() as home:
        capture.OUTBOX = os.path.join(home, "state", "capture-outbox.txt")
        capture.CONFIG = os.path.join(home, "config", "anytype-key")
        before = len(fake.objects)
        code, out = cap(url, "Call", "the", "dentist")
        task = fake.objects[-1]
        check("capture: one line becomes an untriaged Task", code == 0 and len(fake.objects) == before + 1
              and task["type"] == "task" and task["name"] == "Call the dentist" and not task["properties"], out)
        check("capture: a one-line note, host and time", re.fullmatch(r"↳ \S+ · \d{4}-\d\d-\d\d \d\d:\d\d", task["markdown"]),
              task["markdown"])
        fake.objects += [{"id": "pSD", "name": "System Design", "type": "project", "properties": {"capture_tag": "SysDesign"}},
                         {"id": "pTh", "name": "Thesis", "type": "project", "properties": {}}]
        code, out = cap(url, "Draft the cache chapter @Thesis @sysdesign")
        t = fake.objects[-1]
        check("capture: @tags link projects by Capture tag or name, and leave the title",
              code == 0 and t["name"] == "Draft the cache chapter"
              and t["properties"] == {"linked_projects": ["pTh", "pSD"]}, str(t))
        code, out = cap(url, "Read the paper @Nowhere")
        t = fake.objects[-1]
        check("capture: an unknown @tag stays in the title, is reported, and creates no project",
              code == 0 and t["name"] == "Read the paper @Nowhere" and not t["properties"]
              and "no project matches @Nowhere" in out and not any(o["name"] == "Nowhere" for o in fake.objects), out)
        code, out = cap(url, "idea: a habit heatmap")
        sent = [e[3] for e in fake.log if e[1].endswith("/objects")][-1]
        check("capture: \"idea:\" parks an Idea", code == 0 and sent["type"] == "idea"
              and sent["name"] == "a habit heatmap" and sent["properties"] == {"idea_status": "Parked"}, str(sent))
        code, out = cap("http://127.0.0.1:9", "first while AnyType is closed")
        code2, out2 = cap("http://127.0.0.1:9", "second while closed")
        check("capture: AnyType closed, the lines wait in the outbox in order",
              code == 1 and code2 == 1 and capture.outbox_read() == ["first while AnyType is closed", "second while closed"],
              out + out2)
        before = len(fake.objects)
        code, out = cap(url, "third, AnyType open again")
        check("capture: the next capture sends the outbox first, then its own line",
              code == 0 and [o["name"] for o in fake.objects[before:]] ==
              ["first while AnyType is closed", "second while closed", "third, AnyType open again"]
              and capture.outbox_read() == [] and "+2 from the outbox" in out, out)
        os.makedirs(os.path.dirname(capture.CONFIG))
        with open(capture.CONFIG, "w") as f:
            f.write(KEY + "\n")
        code, out = cap(url, "from the hotkey, without the environment", env_key=False)
        check("capture: the key file serves a hotkey that has no environment", code == 0
              and fake.objects[-1]["name"] == "from the hotkey, without the environment", out)
        os.remove(capture.CONFIG)
        code, out = cap(url, "no key anywhere", env_key=False)
        check("capture: no key keeps the line and says where the key goes",
              code == 1 and capture.outbox_read() == ["no key anywhere"] and "anytype-key" in out, out)
        check("capture: the key is never printed", KEY not in out)
        link = os.path.join(home, "bin", "anytype-capture")
        os.makedirs(os.path.dirname(link))
        os.symlink(os.path.abspath(capture.__file__), link)
        p = subprocess.run([sys.executable, "-I", link, "--help"], capture_output=True, text=True)
        check("capture: runs through a symlink outside the clone (the hotkey's path)", p.returncode == 0, p.stderr)


def set_mode(state, mode):
    os.makedirs(os.path.join(state, "umbra"), exist_ok=True)
    path = os.path.join(state, "umbra", "mode")
    if mode:
        with open(path, "w") as f:
            f.write(mode + "\n")
    elif os.path.exists(path):
        os.remove(path)


def test_mode(url, state):
    """The space is a personal account: both tools need the personal Mode (ADR 0007, 0055)."""
    for mode, why in (("work", "not available in work Mode"), ("", "has no Mode")):
        set_mode(state, mode)
        code, out = run(url, "setup", "--apply")
        check(f"setup refused ({mode or 'no Mode'})", code != 0 and why in str(code) and "umbra mode set" in str(code), str(code))
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            code, out = cap(url, "a", "personal", "line")
        check(f"capture refused ({mode or 'no Mode'}), the line shown back, nothing queued",
              code == 2 and why in err.getvalue() and "not captured: a personal line" in err.getvalue()
              and not os.path.exists(capture.OUTBOX), err.getvalue())
    set_mode(state, "personal")


def main():
    state = tempfile.mkdtemp()
    os.environ["XDG_STATE_HOME"] = state
    os.environ.pop("LOCALAPPDATA", None)
    set_mode(state, "personal")
    fake = Fake()
    srv = serve(fake)
    url = f"http://127.0.0.1:{srv.server_address[1]}"
    capture.OUTBOX = os.path.join(state, "never-written-outbox.txt")
    test_mode(url, state)

    code, out = run(url, "setup")
    check("dry run: exit 0", code == 0, out)
    check("dry run: every write carries dry_run=true", writes(fake) and not writes(fake, real_only=True), out)
    check("dry run: nothing stored", len(fake.props) == 7 and not fake.objects and len(fake.types) == 3)
    check("dry run: AnyType's file Size is not taken for ours", "EXISTS  Size" not in out and "property Task size" in out, out)

    # the state the first real --apply left: properties made, types not
    fake6 = Fake()
    srv6 = serve(fake6)
    url6 = f"http://127.0.0.1:{srv6.server_address[1]}"
    for n, f, _ in setup.PROPERTIES:
        fake6.props[n] = {"key": setup.slug(n), "name": n, "format": f}
    code, out = run(url6, "setup")
    check("dry run after the properties: the type steps validate, views over changed types wait",
          code == 0 and "DRY-OK  type Idea" in out and "DRY-OK  type Task: add task_size, anchor_date" in out
          and "LATER   view Today  (needs Task" in out, out)
    check("dry run: steps that need new properties wait", "LATER" in out and "type Project" in out, out)
    check("the key is never printed", KEY not in out)

    fake.log.clear()
    code, out = run(url, "setup", "--apply")
    check("apply: exit 0", code == 0, out)
    check("apply: the only dry runs are the probes of type changes", writes(fake, real_only=True) and all(
        "/types" in e[1] for e in fake.log if e[2].get("dry_run")))
    check("apply: our 10 properties next to AnyType's own", len(fake.props) == 17 and fake.props["Size"]["key"] == "size_in_bytes",
          str(fake.props.keys()))
    check("apply: Idea and Daily created with their fields",
          fake.types.get("Idea", {}).get("fields") == ["idea_status", "idea_priority"]
          and fake.types.get("Daily", {}).get("fields") == ["anchor_filled", "reminders_ok"], str(fake.types))
    check("apply: the condensed Task: size, due date, projects on top; anchor, done, tags, description below; no assignee",
          fake.types["Task"]["featured"] == ["task_size", "due_date", "linked_projects"]
          and fake.types["Task"]["fields"] == ["task_size", "due_date", "linked_projects", "anchor_date", "done", "tag", "description"],
          str(fake.types["Task"]))
    check("apply: AnyType's own Project keeps status, gains ours",
          fake.types["Project"]["fields"] == ["status", "project_status", "definition_of_done", "next_action", "capture_tag"],
          str(fake.types["Project"]))
    patches = [e for e in fake.log if e[0] == "PATCH" and "/types/" in e[1]]
    check("apply: type changes are probed as dry runs, then sent once in the shape that passed",
          [e[2].get("dry_run") for e in patches if e[1].endswith("/task")][:4] == ["true"] * 3 + [None]
          and "recommended_properties" in patches[-1][3]["type_settings"], "\n".join(map(str, patches)))
    pages = [e[3] for e in fake.log if e[1].endswith("/objects") and e[3].get("type") == "page"]
    check("apply: pages use only the shortcut's members", len(pages) == 2 and all(
        set(p) <= {"type", "name", "properties", "markdown"} for p in pages), str(pages))
    names = {o["name"] for o in fake.objects}
    check("apply: 6 views, 2 pages and the Daily template", {"Today", "Open tasks", "Inbox", "Projects board", "Parked ideas",
          "Daily log", "Agent instructions", "Current decisions", "Daily"} == names, str(names))
    tpl = next(e[3] for e in fake.log if e[3].get("kind") == "template" and not e[2].get("dry_run"))
    check("apply: the template is a document for the Daily type", tpl["template_for"] == "daily" and tpl["blocks"])
    today = next(e[3] for e in fake.log if e[1].endswith("/queries") and e[3]["name"] == "Today")
    check("apply: filters name properties by key", today["filter"] == "done = false AND anchor_date = today()", str(today))
    board = [e for e in fake.log if e[0] == "PATCH" and e[1].startswith("/v2/spaces/sp1/objects/")]
    check("apply: Projects board grouped by status",
          len(board) == 1 and board[0][3]["ops"][0]["set"] == {"type": "kanban", "group_by": "project_status"})

    fake.log.clear()
    code, out = run(url, "setup", "--apply")
    check("rerun: exit 0 and no write at all", code == 0 and not writes(fake), "\n".join(map(str, writes(fake))))

    with tempfile.TemporaryDirectory() as vault:
        for rel, _ in setup.MIGRATION:
            os.makedirs(os.path.join(vault, os.path.dirname(rel)), exist_ok=True)
            with open(os.path.join(vault, rel), "w", encoding="utf-8") as f:
                f.write(f"# Title of {rel}\n\nBody of {rel}.\n")
        with open(os.path.join(vault, "TODAY.md"), "w", encoding="utf-8") as f:
            f.write("""# Today

## Proposed Tasks

- P6: After safely restarting WSL, verify timer execution.

### Imported Platform Backlog (04-08)

#### Decisions, Topic Hygiene and Shared Proof

| Proposal | Planned action | Prerequisite | Completion evidence |
|---|---|---|---|
| P8 | Reconcile direction and capacity | User decision | Current goal recorded |

#### Project A - Relay Contract Workbench

| Proposal / story | Planned action | Dependencies | Completion evidence |
|---|---|---|---|
| P12 / A01 | Validate need | P8 | User-confirmed problem note |

### Something after the backlog

| P99 | not in the backlog | x | y |
""")
        before = len(fake.objects)
        code, out = run(url, "migrate", vault, "--apply")
        check("migrate: 13 objects", code == 0 and len(fake.objects) - before == 13, out)
        proj = [e for e in fake.log if e[1].endswith("/objects") and e[3].get("type") == "project"]
        check("migrate: projects start Paused", len(proj) == 5 and all(
            e[3]["properties"] == {"project_status": "Paused"} for e in proj))
        body = next(e[3] for e in fake.log if e[1].endswith("/objects") and e[3].get("name") == "Title of specs/lux-v0.1.md")
        check("migrate: title from the heading, body kept, source noted",
              "Body of specs/lux-v0.1.md." in body["markdown"] and "umbra-vault `specs/lux-v0.1.md`" in body["markdown"]
              and not body["markdown"].lstrip("*").startswith("# "))
        fake.log.clear()
        code, out = run(url, "migrate", vault, "--apply")
        check("migrate rerun: nothing new", code == 0 and not writes(fake), out)
        before = len(fake.objects)
        code, out = run(url, "backlog", vault, "--apply")
        ideas = [e[3] for e in fake.log if e[1].endswith("/objects") and e[3].get("type") == "idea"]
        check("backlog: P8 and P12 / A01 parked, P6 and rows outside the backlog left out",
              code == 0 and len(fake.objects) - before == 2 and
              [i["name"] for i in ideas] == ["P8 · Reconcile direction and capacity", "P12 / A01 · Validate need"]
              and all(i["properties"] == {"idea_status": "Parked"} for i in ideas), out)
        check("backlog: the body keeps the table's columns and group",
              "**Dependencies:** P8" in ideas[1]["markdown"] and "Project A - Relay Contract Workbench" in ideas[1]["markdown"])
        fake.log.clear()
        code, out = run(url, "backlog", vault, "--apply")
        check("backlog rerun: nothing new", code == 0 and not writes(fake), out)
        code, out = run(url, "check", vault)
        check("check: all 13 imports and both ideas found",
              code == 0 and "13 of 13 imported" in out and "2 of 2 parked" in out, out)

    fake4 = Fake()
    fake4.hide_fields = True
    srv4 = serve(fake4)
    code, out = run(f"http://127.0.0.1:{srv4.server_address[1]}", "setup", "--apply")
    check("a type whose fields cannot be read is left alone",
          code == 1 and "cannot read the type's current fields" in out
          and not any(e[0] == "PATCH" and "/types/" in e[1] for e in fake4.log), out)

    # the first real --apply left the properties, Open tasks, a table Projects board and the pages
    fake5 = Fake()
    srv5 = serve(fake5)
    url5 = f"http://127.0.0.1:{srv5.server_address[1]}"
    run(url5, "setup", "--apply")
    board = next(o for o in fake5.objects if o["name"] == "Projects board")
    board.pop("view", None)
    fake5.log.clear()
    code, out = run(url5, "setup", "--apply")
    check("rerun: a board left as a table by an earlier run becomes a board", code == 0 and board.get("view") == "kanban", out)

    # Agent instructions made before the preferences were folded in (the real space, 2026-11-30)
    fake7 = Fake()
    srv7 = serve(fake7)
    url7 = f"http://127.0.0.1:{srv7.server_address[1]}"
    run(url7, "setup", "--apply")
    page = next(o for o in fake7.objects if o["name"] == "Agent instructions")
    check("a new Agent instructions page holds the preferences", setup.PREFERENCES_MARK in page["markdown"])
    page["markdown"] = setup.AGENT_INSTRUCTIONS
    fake7.log.clear()
    code, out = run(url7, "setup", "--apply")
    check("an older Agent instructions page gets the preferences appended",
          code == 0 and page["markdown"].count(setup.PREFERENCES_MARK) == 1, out)
    fake7.log.clear()
    code, out = run(url7, "setup", "--apply")
    check("and only once", code == 0 and not writes(fake7) and page["markdown"].count(setup.PREFERENCES_MARK) == 1, out)

    fake3 = Fake()
    fake3.props["Idea status"] = {"key": "idea_status", "name": "Idea status", "format": "text"}
    srv3 = serve(fake3)
    code, out = run(f"http://127.0.0.1:{srv3.server_address[1]}", "setup")
    check("a name taken by another format fails instead of being reused",
          code == 1 and "the name is taken by a text property (idea_status)" in out, out)

    fake2 = Fake()
    fake2.reject = ("POST", "/properties")
    srv2 = serve(fake2)
    code, out = run(f"http://127.0.0.1:{srv2.server_address[1]}", "setup")
    check("failure: exit 1, the issue and the server example shown",
          code == 1 and "unknown format" in out and "use one of text, select" in out and "server example for 'property'" in out, out)

    test_capture()
    print(f"\nresult: {passed} ok, {failed} fallos")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
