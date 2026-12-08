#!/usr/bin/env python3
"""Set up the AnyType workspace of the refocus plan (docs/plans/refocus.md, Phase 1).

Talks to the AnyType desktop app's local API v2. Every write is a dry run (?dry_run=true) unless
--apply is given; reruns create nothing that exists already (matched by name). The key comes from
ANYTYPE_API_KEY and is never printed.

  python3 -I tools/anytype_setup.py setup                  # dry run: types, properties, views, pages
  python3 -I tools/anytype_setup.py setup --apply
  python3 -I tools/anytype_setup.py migrate ~/dev/umbra-vault [--apply]   # the 13 vault pages
  python3 -I tools/anytype_setup.py backlog ~/dev/umbra-vault [--apply]   # P8-P35 as parked ideas
  python3 -I tools/anytype_setup.py check [~/dev/umbra-vault]   # what exists; with the vault, the imports

Options: --space NAME_OR_ID (needed when the key covers several spaces), --url (ANYTYPE_URL,
default http://127.0.0.1:31009). Stdlib only.
"""
import argparse
import json
import os
import re
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import uuid

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))  # -I leaves the script's dir out
import umbra_mode  # noqa: E402

VERSION = "2025-11-08"

# ── the workspace ────────────────────────────────────────────────────────────

PROPERTIES = [  # name, format, options
    ("Task size", "select", ["Big", "Medium", "Small"]),  # "Size" is AnyType's own file size
    ("Anchor date", "date", []),
    ("Project status", "select", ["Active", "Paused", "Done"]),
    ("Definition of done", "text", []),
    ("Next action", "text", []),
    ("Capture tag", "text", []),  # @tag in a quick capture links the task to this project
    ("Idea status", "select", ["Parked", "Picked", "Dropped"]),
    ("Idea priority", "select", ["P1", "P2", "P3"]),
    ("Anchor filled", "checkbox", []),
    ("Reminders OK", "checkbox", []),
]

TYPES = [  # name, plural, emoji, property names; "Task" is AnyType's own type, extended
    ("Task", "Tasks", "✅", ["Task size", "Anchor date"]),
    ("Project", "Projects", "🎯", ["Project status", "Definition of done", "Next action", "Capture tag"]),
    ("Idea", "Ideas", "💡", ["Idea status", "Idea priority"]),
    ("Daily", "Dailies", "🌅", ["Anchor filled", "Reminders OK"]),
]

# The Task layout (operator, 2026-11-30): condensed. Featured on top, the rest below in this order,
# then any other field the type has; Assignee goes (it is always the operator).
TASK_LAYOUT = {"featured": ["Task size", "Due date", "Linked projects"],
               "details": ["Anchor date", "Done", "Tag", "Description"],
               "drop": ["Assignee"]}

QUERIES = [  # name, type, filter ({Property} = its key), sorts, kanban group-by property
    ("Today", "Task", "done = false AND {Anchor date} = today()", [("Task size", "asc")], None),
    ("Open tasks", "Task", "done = false", [("due_date", "asc")], None),
    ("Inbox", "Task", "done = false AND {Task size} IS EMPTY", [("created_date", "desc")], None),
    ("Projects board", "Project", "", [], "Project status"),
    ("Parked ideas", "Idea", '{Idea status} = "Parked"', [("Idea priority", "asc")], None),
    ("Daily log", "Daily", "", [("name", "desc")], None),
]

DAILY_BLOCKS = [  # block types from the server's template example
    {"type": "heading_2", "text": "Morning anchor (Rule 1-2-3)"},
    {"type": "checkbox", "text": "At most 1 Big, 2 Medium and 3 Small tasks have today's Anchor date (the Today view); then tick Anchor filled"},
    {"type": "heading_2", "text": "Notes"},
    {"type": "heading_2", "text": "End of day"},
    {"type": "checkbox", "text": "Every reminder of the day fired on the phone and the PC; then tick Reminders OK"},
]

AGENT_INSTRUCTIONS = """These rules replace the old vault's INSTRUCTIONS.md for every agent working in this space (Claude Code through the AnyType MCP server, scripts through the API).

## What lives here
- **Task**: anything to do. A Due date with a time becomes a reminder on the phone and the PC (the bridge copies it to Google Tasks). Task size is Big, Medium or Small. Anchor date is the day the task is in the morning anchor. A task without a Task size is untriaged and shows in the Inbox view; quick captures land there.
- **Project**: one outcome, with a Definition of done and a Next action. Project status is Active, Paused or Done. Its Capture tag (or its name without spaces) is what @tag in a quick capture matches.
- **Idea**: anything new. Idea status is Parked, Picked or Dropped; Idea priority is P1, P2 or P3.
- **Daily**: one per day, named YYYY-MM-DD, from the Daily template.

## Rules
1. A new idea is parked, never started: create an Idea with status Parked and ask the operator for its priority. Create no task or project for it.
2. At most one project is Active. Pick a parked idea only when no project is Active, and only with the operator's yes, normally at the monthly review.
3. The morning anchor holds at most 1 Big, 2 Medium and 3 Small tasks (Anchor date = today). Refuse one more; offer to park it or move it to another day.
4. Complete a task by setting Done. Never delete or archive an object; that is the operator's call.
5. When the operator decides something, edit Current decisions in place. Never add an entry that contradicts an existing one, and never keep two versions.
6. Work material never enters this space. If something looks like company material, stop and ask.
7. Do not change types, properties or views without asking.
"""

PREFERENCES = """## Preferences
Confirmed by the operator on 2026-10-12 and 2026-10-27 (the vault's system/preferences.md).

### Communication
- Concise but in depth: keep the reasoning and trade-offs; drop repetition and jargon.
- Lead with what and why; the how follows.
- Use a small diagram when it says more than a long explanation.
- Be direct and collaborative; never put motivational language in place of technical reasoning.
- Typed and dictated input are both fine; assume neither.
- Rules and agent instructions in English; content and conversation in Spanish or English.

### Collaboration
- Work in phases. At each phase exit, restate the idea, name the open trade-offs, and wait for the operator's approval or refinements.
- Flag work that drifts from the current goal and let the operator decide; by default it becomes a parked Idea.
- Never silently promote a proposal, publish content or change scope. Routine upkeep may record reported progress, draft summaries and propose tasks.

### Focus and learning
- Focused tasks and one list for today (the Today view) beat elaborate project-management systems; Notion-style templates did not stick.
- The operator writes two or three pages a day in a notebook and in Markdown (brainstorms, diagrams, tasks). Help bring them in as captures, without rewriting them.
- Learning is in-depth videos, design-relevant research and practice, often followed by an AI-assisted POC.
- After a gap, offer one concrete next action and the open question. Never demand a streak or punish skipped days.

### Outputs and reviews
- End of day: what got done, plus optional short feedback, in the Daily note.
- Weekly and monthly reviews: lessons and takeaways first, then direction changes and proposed next tasks.
- Wanted public outputs: articles, POC demos and tech talks. Nothing is published without the operator's approval.
- Repository documentation is essential and shared work.
- Keep original input as written; put edited synthesis in a separate object.

### Scope
- Personal projects and sanitized professional lessons only.
- Work context: company Copilot and company Claude Code only; no personal Claude or Gemini with company code; no external MCP server (a local one is fine); work material stays on the work laptop.
- Tech Lead positioning: connect the big-picture architecture with detailed behavior, use cases, scaling and the end-user experience.
- Superseded by the refocus (see Current decisions): Lux as the priority (now the AnyType workspace, then one finished project) and the reported capacity (now 5 hours a week).
"""

PREFERENCES_MARK = "Lead with what and why"  # present once the section is on the page

CURRENT_DECISIONS = """Edit in place; this page holds only what is true now. Source: the refocus plan of 2026-11-30.

## Goal
By 2027-01-24 the operator runs every day from AnyType (morning anchor, projects view, capture on phone and PC), reminders reach phone and PC through the AnyType and Google Tasks bridge, one project is finished, and nothing new starts unless it comes from Parked ideas. Budget: 5 hours a week, one hour a day.

## Decisions
- AnyType is the source of truth for tasks, notes and ideas. The Git vault was deleted on 2026-11-30, after its 13 pages and 28 backlog proposals were checked in this space.
- Proof of daily use: the morning anchor filled on 14 of 15 days. A missed day does not reset the count.
- Reminders: a bridge copies tasks with a due date to Google Tasks, which notifies phone and PC. Phone agents (Claude, Gemini) work through Google Tasks for now.
- The bridge runs on the PC under Omarchy and Windows (dual boot, never both at once). It keeps no local state: each link lives on the two tasks. One scoped key per system, API v2.
- Habits are reserved time blocks: recurring Google Calendar events.
- The work laptop never joins this space. The AI-Standard's work mode allows only the company's tools.
- No ADRs for this workspace: this page is the decision record.

## Deferred
um as a terminal client over AnyType; the hub write-up; an always-on bridge on a free VM; phone agents writing AnyType directly; Hermes and similar tools; AI suggestions beyond the drift guard.
"""

PAGES = [("Agent instructions", AGENT_INSTRUCTIONS + "\n" + PREFERENCES), ("Current decisions", CURRENT_DECISIONS)]

MIGRATION = [  # vault path, type; projects start Paused (the operator picks the one to finish)
    ("projects/delivery-recovery-lab.md", "Project"), ("projects/dotfiles.md", "Project"),
    ("projects/relay.md", "Project"), ("projects/tech-lead-portfolio.md", "Project"),
    ("projects/tree-explorer.md", "Project"),
    ("knowledge/lessons.md", "page"), ("knowledge/platform-evidence.md", "page"),
    ("journal/2026-10-12.md", "page"), ("journal/2026-10-27.md", "page"),
    ("specs/lux-alpha-delivery.md", "page"), ("specs/lux-g3-closure.md", "page"),
    ("specs/lux-gate3-cli.md", "page"), ("specs/lux-v0.1.md", "page"),
]

# ── API client ───────────────────────────────────────────────────────────────


class ApiError(Exception):
    def __init__(self, status, body):
        super().__init__(f"HTTP {status}")
        self.status, self.body = status, body


class Client:
    def __init__(self, url, key, apply):
        self.url, self.key, self.apply = url.rstrip("/"), key, apply
        # localhost only: never route through a proxy from the environment
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

    def call(self, method, path, body=None, params=None, write=False, dry=False):
        params = dict(params or {})
        if write and (dry or not self.apply):
            params["dry_run"] = "true"
        q = ("?" + urllib.parse.urlencode(params)) if params else ""
        req = urllib.request.Request(self.url + path + q, method=method)
        req.add_header("Authorization", "Bearer " + self.key)
        req.add_header("Anytype-Version", VERSION)
        if write:
            req.add_header("Idempotency-Key", str(uuid.uuid4()))
        data = None
        if body is not None:
            data = json.dumps(body).encode()
            req.add_header("Content-Type", "application/json")
        try:
            with self.opener.open(req, data=data, timeout=30) as r:
                raw = r.read()
        except urllib.error.HTTPError as e:
            raw = e.read()
            try:
                parsed = json.loads(raw)
            except ValueError:
                parsed = {"message": raw.decode(errors="replace")[:300]}
            raise ApiError(e.code, parsed) from None
        return json.loads(raw) if raw else {}

    def get(self, path, params=None):
        return self.call("GET", path, params=params)

    def text(self, path, params=None):
        """A read whose body may be Markdown rather than JSON (?format=md)."""
        q = "?" + urllib.parse.urlencode(params) if params else ""
        req = urllib.request.Request(self.url + path + q)
        req.add_header("Authorization", "Bearer " + self.key)
        req.add_header("Anytype-Version", VERSION)
        try:
            with self.opener.open(req, timeout=30) as r:
                return r.read().decode("utf-8", errors="replace")
        except urllib.error.HTTPError as e:
            raise ApiError(e.code, {"message": e.read().decode(errors="replace")[:300]}) from None

    def rows(self, path):
        d = self.get(path, {"limit": 1000})
        return d.get("data", []) if isinstance(d, dict) else d


def slug(name):
    return re.sub(r"[^a-z0-9]+", "_", name.lower()).strip("_")


# ── the run ──────────────────────────────────────────────────────────────────


class Run:
    def __init__(self, c, space):
        self.c, self.space, self.failed, self.examples, self.dumps = c, space, 0, {}, {}
        self.pending = set()  # names a dry run would create: steps that need them wait for --apply
        self.base = f"/v2/spaces/{urllib.parse.quote(space)}"

    def later(self, what, needs):
        """A dry run cannot validate a step that uses something it has not created yet."""
        waiting = sorted(set(needs) & self.pending)
        if waiting and not self.c.apply:
            self.say("LATER", what, "needs " + ", ".join(waiting) + " first; checked by --apply")
            return True
        return False

    def say(self, status, what, detail=""):
        print(f"  {status:<7} {what}" + (f"  ({detail})" if detail else ""))

    def write(self, kind, what, method, path, body, params=None):
        """One mutation: dry run or real; on failure print the server's issues and example."""
        try:
            r = self.c.call(method, self.base + path, body, params, write=True)
            self.say("DRY-OK" if not self.c.apply else "DONE", what)
            return r
        except ApiError as e:
            self.failed += 1
            self.say("FAIL", what, f"HTTP {e.status} {e.body.get('code', '')}")
            print("          " + str(e.body.get("message", ""))[:400])
            for i in e.body.get("issues", [])[:5]:
                print(f"          - {i.get('path')}: {i.get('message')} {i.get('hint') or ''}".rstrip())
            if kind not in self.examples:
                self.examples[kind] = self.schema_example(kind)
                print("          server example for '%s':\n%s" % (kind, indent(self.examples[kind])))
            return None

    def probe(self, kind, what, method, path, candidates):
        """Try each body as a dry run and send the first the API accepts (for real with --apply).
        Used where the v2 shape is not documented; nothing is written until one validates."""
        last = None
        for i, body in enumerate(candidates, 1):
            try:
                self.c.call(method, self.base + path, body, write=True, dry=True)
            except ApiError as e:
                last = e
                continue
            if not self.c.apply:
                self.say("DRY-OK", what, f"shape {i} of {len(candidates)}")
                return {}
            return self.write(kind, what + f" (shape {i})", method, path, body)
        self.failed += 1
        self.say("FAIL", what, f"no shape of {len(candidates)} accepted; last: HTTP {last.status} {last.body.get('code', '')}")
        print("          " + str(last.body.get("message", ""))[:400])
        for i in last.body.get("issues", [])[:5]:
            print(f"          - {i.get('path')}: {i.get('message')} {i.get('hint') or ''}".rstrip())
        self.dump(kind)
        return None

    def dump(self, kind, extra=None):
        """Save the server's schema for `kind` (and what else helps) for the next fix; no secrets."""
        out = self.dumps.setdefault(kind, {"schema": self.c.get(f"/v2/schemas/{kind}")})
        out.update(extra or {})  # one file per kind, holding what every failed step added
        path = os.path.join(tempfile.gettempdir(), f"anytype-setup-{kind.replace('/', '-')}.json")
        with open(path, "w", encoding="utf-8") as f:
            json.dump(out, f, ensure_ascii=False, indent=1)
        print(f"          saved the server's schema to {path} (paste it to fix this step)")

    def type_doc(self, tkey):
        try:
            return self.c.get(f"{self.base}/types/{urllib.parse.quote(tkey)}")
        except ApiError:
            return None

    def schema_example(self, kind):
        try:
            s = self.c.get(f"/v2/schemas/{kind}")
        except ApiError as e:
            return f"(no schema: HTTP {e.status})"
        ex = s.get("example", s.get("examples", s)) if isinstance(s, dict) else s
        return json.dumps(ex, ensure_ascii=False)[:1500]

    def find(self, name, type_key=None):
        body = {"filter": f'name = "{name}"'}
        if type_key:
            body["type"] = type_key
        try:
            d = self.c.call("POST", self.base + "/search", body)
        except ApiError:
            return None
        rows = d.get("data", []) if isinstance(d, dict) else []
        return next((r for r in rows if r.get("name") == name), None)

    # properties
    def properties(self):
        props = {p.get("name"): p for p in self.c.rows(self.base + "/properties")}
        print("# properties")
        for name, fmt, options in PROPERTIES:
            if name in props:
                have = props[name].get("format")
                if have and have != fmt:  # the name belongs to another property: never reuse it
                    self.failed += 1
                    self.say("FAIL", f"property {name}", f"the name is taken by a {have} property "
                             f"({props[name].get('key', '?')}); rename ours in PROPERTIES")
                    self.pending.add(name)
                    continue
                self.say("EXISTS", name, props[name].get("key", ""))
                continue
            body = {"name": name, "format": fmt}
            if options:
                body["options"] = [{"name": o} for o in options]
            r = self.write("property", f"property {name} ({fmt})", "POST", "/properties", body)
            if r and self.c.apply:
                props[name] = r.get("property", r)
            elif not self.c.apply:
                self.pending.add(name)
        return {n: (p.get("key") or slug(n)) for n, p in props.items()}

    # types
    def types(self, keys):
        types = {t.get("name"): t for t in self.c.rows(self.base + "/types")}
        fmts = {n: f for n, f, _ in PROPERTIES}
        print("# types")
        out = {}
        for name, plural, emoji, prop_names in TYPES:
            if self.later(f"type {name}", prop_names):
                out[name] = (types.get(name) or {}).get("key") or slug(name)
                if name not in types:
                    self.pending.add(name)
                continue
            want = [keys.get(p, slug(p)) for p in prop_names]
            if name in types:
                tkey = types[name].get("key") or slug(name)
                out[name] = tkey
                self.extend_type(name, tkey, want)
                continue
            defs = [  # "the member that names a property is spelled property" (API, 2026-11-30)
                [{"property": k} for k in want],
                [{"property": k, "name": p, "format": fmts[p]} for k, p in zip(want, prop_names)],
            ]
            body = lambda d: {"name": name, "plural_name": plural, "layout": "basic",
                              "icon": {"format": "emoji", "emoji": emoji}, "property_definitions": d}
            r = self.probe("type", f"type {name}", "POST", "/types", [body(d) for d in defs])
            if not self.c.apply:
                self.pending.add(name)
            t = (r or {}).get("type", r or {})
            out[name] = t.get("key") or slug(name)
            if r and self.c.apply:
                self.verify_type(name, out[name], want)
        return out

    def extend_type(self, name, tkey, want):
        """Add properties to an existing type, keeping every field it has. Its current fields come
        from the type document; when they cannot be read, nothing is sent (a list could replace)."""
        doc = self.type_doc(tkey)
        have = field_keys(doc)
        missing = [k for k in want if k not in have]
        if not missing:
            self.say("EXISTS", f"type {name}", tkey)
            return
        what = f"type {name}: add {', '.join(missing)}"
        self.pending.add(name)  # views over this type can use the new fields only after the write
        if not have:
            self.failed += 1
            self.say("FAIL", what, "cannot read the type's current fields; sending a list could drop them")
            self.dump("type", {f"type_document {name}": doc})
            return
        keys = sorted(have) + missing
        defs = [{"property": k} for k in keys]
        r = self.probe("type", what, "PATCH", f"/types/{urllib.parse.quote(tkey)}", [
            {"type_settings": {"property_definitions": defs}},
            {"type_settings": {"properties": defs}},
            {"type_settings": {"recommended_properties": keys}},
            {"type_settings": {"recommended_relations": keys}},
        ])
        if r is not None and self.c.apply:
            self.pending.discard(name)
            self.verify_type(name, tkey, sorted(have) + missing)

    def verify_type(self, name, tkey, keys):
        """After a real write: the type document must list every key, the old ones included."""
        have = field_keys(self.type_doc(tkey))
        lost = [k for k in keys if k not in have]
        if lost:
            self.failed += 1
            self.say("FAIL", f"type {name}: check after the write", "missing " + ", ".join(lost))
            self.dump("type", {f"type_document {name}": self.type_doc(tkey)})

    def key_for(self, keys, name):
        """A property's key from its display name, matched without case, spaces or plural s."""
        want = re.sub(r"[^a-z0-9]", "", name.lower()).rstrip("s")
        for n, k in keys.items():
            if re.sub(r"[^a-z0-9]", "", (n or "").lower()).rstrip("s") == want:
                return k
        return None

    def task_layout(self, keys, tkeys):
        """Featured fields first, the details after, Assignee off the Task type. A field list may
        replace the old one, so every field the type keeps is sent, and the result is read back."""
        print("# task layout")
        if self.later("Task layout", ["Task", "Task size", "Anchor date"]):
            return
        tkey = tkeys["Task"]
        doc = self.type_doc(tkey)
        have = field_list(doc)
        if not have:
            self.failed += 1
            self.say("FAIL", "Task layout", "cannot read the type's current fields; sending a list could drop them")
            self.dump("type", {"type_document Task": doc})
            return
        k = lambda names: [x for x in (self.key_for(keys, n) for n in names) if x]
        featured, drop = k(TASK_LAYOUT["featured"]), set(k(TASK_LAYOUT["drop"]))
        details = [x for x in k(TASK_LAYOUT["details"]) if x not in featured]
        rest = details + [x for x in have if x not in featured and x not in details and x not in drop]
        sections = field_sections(doc)
        shown = [x for x in have if sections.get(x) == "featured"] if sections else have[:len(featured)]
        if not (drop & set(have)) and shown == featured and [x for x in have if x not in featured] == rest:
            self.say("EXISTS", "Task layout", "featured: " + ", ".join(featured))
            return
        r = self.probe("type", "Task layout: featured " + ", ".join(featured) + (f"; drop {', '.join(sorted(drop & set(have)))}" if drop & set(have) else ""),
                       "PATCH", f"/types/{urllib.parse.quote(tkey)}", [
            {"type_settings": {"property_definitions": [{"property": x, "section": "featured"} for x in featured]
                               + [{"property": x} for x in rest]}},
            {"type_settings": {"recommended_featured_properties": featured, "recommended_properties": rest}},
            {"type_settings": {"featured_properties": featured, "recommended_properties": rest}},
        ])
        if r is not None and self.c.apply:
            self.verify_type("Task", tkey, featured + rest)
            left = drop & set(field_list(self.type_doc(tkey)))
            if left:
                self.failed += 1
                self.say("FAIL", "Task layout: check after the write", "still has " + ", ".join(sorted(left)))

    def template(self, tkeys):
        print("# template")
        tkey = tkeys["Daily"]
        if self.later("template Daily", ["Daily"]):
            return
        if self.find("Daily", "template"):
            self.say("EXISTS", "template Daily")
            return
        self.write("template", "template Daily (morning anchor)", "POST", "/objects",
                   {"kind": "template", "type": "template", "template_for": tkey,
                    "properties": {"name": "Daily"}, "blocks": DAILY_BLOCKS})

    def queries(self, keys, tkeys):
        print("# views")
        for name, tname, flt, sorts, group in QUERIES:
            used = [p for p, *_ in PROPERTIES if "{" + p + "}" in flt]
            needs = [tname] + [p for p, _ in sorts] + ([group] if group else []) + used
            if self.later(f"view {name}", needs):
                continue
            for p in used:
                flt = flt.replace("{" + p + "}", keys.get(p, slug(p)))
            row = self.find(name, "set")
            if row:
                self.say("EXISTS", f"view {name}")
            else:
                body = {"name": name, "type": tkeys.get(tname, slug(tname))}
                if flt:
                    body["filter"] = flt
                if sorts:
                    body["sorts"] = [{"property": keys.get(p, p), "direction": d} for p, d in sorts]
                r = self.write("query", f"view {name}", "POST", "/queries", body)
                row = (r or {}).get("object") or r
            if group and row and row.get("id") and not self.is_board(row["id"]):  # also an earlier run's view
                self.write("ops/update_view", f"view {name}: board by {group}", "PATCH", f"/objects/{row['id']}",
                           {"ops": [{"op": "update_view", "set": {"type": "kanban", "group_by": keys.get(group, slug(group))}}]})

    def is_board(self, oid):
        """Whether a view object already shows a kanban (reruns then leave it alone)."""
        try:
            return '"kanban"' in json.dumps(self.c.get(f"{self.base}/objects/{oid}"))
        except ApiError:
            return False

    def obj(self, type_key, name, markdown, props=None, what=None):
        """The object shortcut: only type, name, properties and markdown (no icon: that needs the
        full document format, and an icon is one click in the app)."""
        if self.find(name):
            self.say("EXISTS", what or name)
            return False
        body = {"type": type_key, "name": name, "markdown": markdown}
        if props:
            body["properties"] = props
        return self.write("shortcut", what or name, "POST", "/objects", body) is not None

    def pages(self):
        print("# pages")
        for name, md in PAGES:
            self.obj("page", name, md)
        self.ensure_preferences()

    def ensure_preferences(self):
        """Agent instructions made before the preferences were folded in get them appended, once."""
        row = self.find("Agent instructions")
        if not row or not row.get("id"):
            return
        try:
            text = self.c.text(f"{self.base}/objects/{row['id']}", {"format": "md"})
        except ApiError as e:
            self.failed += 1
            self.say("FAIL", "Agent instructions: read", f"HTTP {e.status}")
            return
        if PREFERENCES_MARK in text:
            self.say("EXISTS", "Agent instructions: preferences")
            return
        self.write("ops/insert_blocks", "Agent instructions: add preferences", "PATCH", f"/objects/{row['id']}",
                   {"ops": [{"op": "insert_blocks", "position": "last", "markdown": PREFERENCES}]})


def field_keys(doc):
    """The property keys a type document lists as its fields: every {key, format} pair in it, and
    every {property: key} reference (the spelling the v2 type document takes)."""
    found = set()

    def walk(x):
        if isinstance(x, dict):
            if isinstance(x.get("key"), str) and "format" in x:
                found.add(x["key"])
            if isinstance(x.get("property"), str):
                found.add(x["property"])
            for v in x.values():
                walk(v)
        elif isinstance(x, list):
            for v in x:
                walk(v)
    walk(doc)
    return found


def field_list(doc):
    """The type document's fields in order: {property: key} references, else {key, format} pairs."""
    out = []

    def walk(x):
        if isinstance(x, dict):
            k = x.get("property") if isinstance(x.get("property"), str) else (
                x.get("key") if isinstance(x.get("key"), str) and "format" in x else None)
            if k and k not in out:
                out.append(k)
            for v in x.values():
                walk(v)
        elif isinstance(x, list):
            for v in x:
                walk(v)
    walk(doc)
    return out


def field_sections(doc):
    """property key -> section, where the type document says (e.g. "featured")."""
    out = {}

    def walk(x):
        if isinstance(x, dict):
            if isinstance(x.get("property"), str) and isinstance(x.get("section"), str):
                out[x["property"]] = x["section"]
            for v in x.values():
                walk(v)
        elif isinstance(x, list):
            for v in x:
                walk(v)
    walk(doc)
    return out


def indent(s):
    return "\n".join("            " + line for line in s.splitlines())


def resolve_space(c, wanted):
    spaces = c.rows("/v2/spaces")
    if wanted:
        hit = [s for s in spaces if wanted in (s.get("id"), s.get("name"))]
    else:
        hit = spaces if len(spaces) == 1 else []
    if len(hit) != 1:
        names = ", ".join(f"{s.get('name')!r}" for s in spaces) or "none"
        sys.exit(f"anytype_setup: pick one space with --space (this key sees: {names})")
    return hit[0]["id"], hit[0].get("name", "")


def migrate(run, vault, tkeys, keys):
    print("# migration from " + vault)
    made = 0
    for rel, tname in MIGRATION:
        path = os.path.join(vault, rel)
        if not os.path.isfile(path):
            run.failed += 1
            run.say("FAIL", rel, "missing")
            continue
        text = open(path, encoding="utf-8").read()
        first, _, rest = text.partition("\n")
        name = first.lstrip("# ").strip() if first.startswith("#") else os.path.basename(rel)[:-3]
        md = f"*Imported from umbra-vault `{rel}` on the refocus; links to other vault files are not followed.*\n\n" + rest.lstrip("\n")
        if tname == "Project" and run.later(f"{rel} -> {name}", ["Project", "Project status"]):
            continue
        props = {keys.get("Project status", "project_status"): "Paused"} if tname == "Project" else None
        type_key = tkeys.get(tname, tname) if tname != "page" else "page"
        made += run.obj(type_key, name, md, props, what=f"{rel} -> {name}")
    return made


def backlog_rows(vault):
    """The proposals P8-P35 of the vault's TODAY.md ("Imported Platform Backlog"), one per table row.
    P6 (the Lux alpha's timer) is superseded by the bridge; P1 and P2 live on inside P12."""
    rows, group, header = [], "", []
    in_backlog = False
    for line in open(os.path.join(vault, "TODAY.md"), encoding="utf-8"):
        line = line.rstrip("\n")
        if line.startswith("### "):
            in_backlog = "Imported Platform Backlog" in line
        if not in_backlog:
            continue
        if line.startswith("#### "):
            group = line[5:].strip()
        elif line.startswith("|") and not line.startswith("|---"):
            cells = [c.strip() for c in line.strip("|").split("|")]
            if re.match(r"P\d+", cells[0]):
                rows.append((group, header, cells))
            else:
                header = cells
    return rows


def backlog_name(cells):
    return f"{cells[0]} · {cells[1]}"


def backlog(run, vault, tkeys, keys):
    print("# backlog from " + os.path.join(vault, "TODAY.md"))
    if run.later("backlog ideas", ["Idea", "Idea status"]):
        return 0
    made = 0
    for group, header, cells in backlog_rows(vault):
        md = f"*From the vault's imported platform backlog ({group}); priority still to be set.*\n\n"
        md += "\n".join(f"**{h}:** {c}" for h, c in zip(header[1:], cells[1:]))
        props = {keys.get("Idea status", "idea_status"): "Parked"}
        made += run.obj(tkeys.get("Idea", "idea"), backlog_name(cells), md, props, what=cells[0])
    return made


def migrated_names(vault):
    out = []
    for rel, _ in MIGRATION:
        first = open(os.path.join(vault, rel), encoding="utf-8").readline()
        out.append(first.lstrip("# ").strip() if first.startswith("#") else os.path.basename(rel)[:-3])
    return out


def check(run, vault=None):
    print("# check")
    for name, _, _, _ in TYPES:
        try:
            d = run.c.call("POST", run.base + "/search", {"type": name}, params={"limit": 1})
            run.say("COUNT", name, str(d.get("total", "?")))
        except ApiError as e:
            run.say("FAIL", name, f"HTTP {e.status}")
            run.failed += 1
    for name, *_ in QUERIES:
        run.say("OK" if run.find(name, "set") else "MISSING", f"view {name}")
    for name, *_ in PAGES:
        run.say("OK" if run.find(name) else "MISSING", f"page {name}")
    if vault:
        ideas = [backlog_name(c) for _, _, c in backlog_rows(vault)]
        found = sum(1 for n in ideas if run.find(n))
        run.say("OK" if found == len(ideas) else "MISSING", "backlog", f"{found} of {len(ideas)} parked")
        if found != len(ideas):
            run.failed += 1
        names = migrated_names(vault)
        found = sum(1 for n in names if run.find(n))
        run.say("OK" if found == len(names) else "MISSING", "migration", f"{found} of {len(names)} imported")
        if found != len(names):
            run.failed += 1


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    ap.add_argument("command", choices=["setup", "migrate", "backlog", "check"])
    ap.add_argument("vault", nargs="?", help="migrate, backlog, check: path to a clone of umbra-vault")
    ap.add_argument("--apply", action="store_true", help="write for real (default: dry run)")
    ap.add_argument("--space", help="space name or id")
    ap.add_argument("--url", default=os.environ.get("ANYTYPE_URL", "http://127.0.0.1:31009"))
    a = ap.parse_args(argv)
    umbra_mode.require("anytype_setup", "personal")  # a personal account: never in work Mode (ADR 0007, 0055)
    key = os.environ.get("ANYTYPE_API_KEY", "")
    if not key:
        sys.exit("anytype_setup: set ANYTYPE_API_KEY (a key with write access to the space)")
    if a.command in ("migrate", "backlog") and not a.vault:
        sys.exit(f"anytype_setup: {a.command} needs the path to umbra-vault")
    c = Client(a.url, key, a.apply)
    try:
        space, sname = resolve_space(c, a.space)
    except ApiError as e:
        sys.exit(f"anytype_setup: cannot list spaces: HTTP {e.status} {e.body.get('message', '')}")
    print(f"space: {sname} · {'APPLY' if a.apply else 'DRY RUN (nothing is written; add --apply)'}")
    run = Run(c, space)
    if a.command == "check":
        check(run, a.vault)
    else:
        keys = run.properties()
        tkeys = run.types(keys)
        if a.command == "setup":
            run.task_layout(keys, tkeys)
            run.template(tkeys)
            run.queries(keys, tkeys)
            run.pages()
        elif a.command == "migrate":
            migrate(run, a.vault, tkeys, keys)
        else:
            backlog(run, a.vault, tkeys, keys)
    print(f"\nresult: {run.failed} failed")
    return 1 if run.failed else 0


if __name__ == "__main__":
    sys.exit(main())
