#!/usr/bin/env python3
"""Checks of the AI-Standard (ADR 0028). Usage: python3 -I tools/check.py [conflict|dup|budget|links|sources|all]

conflict  two files that load for the same sample path share a rule key, and neither rule says
          `overrides <ID>`; rule IDs are unique.
dup       the same rule text (normalized) appears in two places.
budget    token estimates (chars / 4) per agent and loading class against the manifest budgets.
links     relative Markdown links in standard/, adapters/ and README files resolve.
sources   every domain file has a Sources line with a version or a recorded decision.
"""
import os
import re
import sys
import tomllib

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
STD = os.path.join(ROOT, "standard")
MANIFEST = tomllib.load(open(os.path.join(STD, "manifest.toml"), "rb"))
RULE = re.compile(r"^- \*\*(?P<id>[A-Z]+(?:-[A-Z0-9]+)+)\*\* \((?P<key>[a-z0-9-]+)\) (?P<text>.+)$", re.M)


def read(rel):
    return open(os.path.join(ROOT, rel), encoding="utf-8").read()


def glob_re(pattern):
    out, i = "", 0
    while i < len(pattern):
        if pattern.startswith("**/", i):
            out += "(?:.*/)?"
            i += 3
        elif pattern.startswith("**", i):
            out += ".*"
            i += 2
        elif pattern[i] == "*":
            out += "[^/]*"
            i += 1
        else:
            out += re.escape(pattern[i])
            i += 1
    return re.compile(out + r"\Z")


def rules(entry):
    return [m.groupdict() | {"file": entry["id"]} for m in RULE.finditer(read("standard/" + entry["path"]))]


def loaded_for(path):
    files = [f for f in MANIFEST["file"] if f["layer"] == "global"]
    files += [f for f in MANIFEST["file"] if f["layer"] == "path" and any(glob_re(g).match(path) for g in f["globs"])]
    return files


def check_conflict():
    problems, ids = [], {}
    for f in MANIFEST["file"]:
        for r in rules(f):
            if r["id"] in ids:
                problems.append(f"rule ID {r['id']} in {f['id']} and {ids[r['id']]}")
            ids[r["id"]] = f["id"]
    resolved = set()
    for path in MANIFEST["samples"]["paths"]:
        by_key = {}
        for f in loaded_for(path):
            for r in rules(f):
                by_key.setdefault(r["key"], []).append(r)
        for key, rs in by_key.items():
            files = {r["file"] for r in rs}
            if len(files) < 2:
                continue
            if any(re.search(r"overrides (" + "|".join(re.escape(o["id"]) for o in rs if o is not r) + ")", r["text"]) for r in rs):
                resolved.add((key, tuple(sorted(files))))
                continue
            problems.append(f"{path}: key '{key}' in {', '.join(sorted(files))}")
    for key, files in sorted(resolved):
        print(f"  resolved: '{key}' in {', '.join(files)} (overrides)")
    unmatched = [f["id"] for f in MANIFEST["file"] if f["layer"] == "path"
                 and not any(glob_re(g).match(p) for g in f["globs"] for p in MANIFEST["samples"]["paths"])]
    if unmatched:
        problems.append("no sample path loads: " + ", ".join(unmatched))
    return problems, f"{len(ids)} rules, {len(MANIFEST['samples']['paths'])} sample paths"


def norm(text):
    return re.sub(r"[^a-z0-9]+", " ", text.lower()).strip()


def check_dup():
    seen, problems = {}, []
    for f in MANIFEST["file"]:
        for r in rules(f):
            n = norm(r["text"])
            if n in seen:
                problems.append(f"{r['id']} repeats {seen[n]}")
            seen[n] = r["id"]
    return problems, f"{len(seen)} distinct rule texts"


def tokens(text):
    return (len(text) + 3) // 4


def front_desc(rel):
    m = re.search(r'^description: "?(.*?)"?$', read(rel), re.M)
    return m.group(1) if m else ""


def check_budget():
    b, problems, table = MANIFEST["budget"], [], []
    a = "adapters"
    walk = lambda d: sorted(os.path.relpath(os.path.join(x, n), ROOT) for x, _, ns in os.walk(os.path.join(ROOT, d)) for n in ns)
    # Always-loaded per agent: the global layer plus every description loaded up front.
    claude_desc = [f for f in walk(f"{a}/claude/skills") + walk(f"{a}/claude/agents")]
    agy_desc = walk(f"{a}/agy/skills")
    always = {
        "claude": tokens(read(f"{a}/claude/rules/umbra-global.md")) + sum(tokens(front_desc(f)) + 10 for f in claude_desc),
        "copilot": tokens(read(f"{a}/copilot/copilot-instructions.md")),
        "agy": tokens(read(f"{a}/agy/rules/umbra-global.md")) + sum(tokens(front_desc(f)) + 10 for f in agy_desc),
    }
    for agent, t in always.items():
        table.append(f"  {agent:8} always-loaded ≈ {t:5} / {b['always']}")
        if t > b["always"]:
            problems.append(f"{agent} always-loaded {t} > {b['always']}")
    path_max = max((tokens(read("standard/" + f["path"])), f["id"]) for f in MANIFEST["file"] if f["layer"] == "path")
    wf_max = max((tokens(read("standard/" + f["path"])), f["id"]) for f in MANIFEST["file"] if f["layer"] == "workflow")
    for f in MANIFEST["file"]:
        t = tokens(read("standard/" + f["path"]))
        if f["layer"] == "path" and t > b["path"]:
            problems.append(f"{f['id']} path-scoped {t} > {b['path']}")
        if f["layer"] == "workflow" and t > b["workflow"]:
            problems.append(f"{f['id']} workflow {t} > {b['workflow']}")
    table.append(f"  path-scoped largest ≈ {path_max[0]} ({path_max[1]}) / {b['path']}")
    table.append(f"  on-demand largest ≈ {wf_max[0]} ({wf_max[1]}) / {b['workflow']}")
    print("\n".join(table))
    return problems, "estimates = chars / 4"


def check_links():
    problems, n = [], 0
    for d, _, names in os.walk(ROOT):
        if "/.git" in d or "/.venv" in d or "/node_modules" in d or "/evals/fixtures" in d:
            continue
        for name in names:
            if not name.endswith(".md"):
                continue
            path = os.path.join(d, name)
            text = re.sub(r"`[^`\n]*`", "", open(path, encoding="utf-8").read())
            for target in re.findall(r"\]\(([^)\s]+)\)", text):
                if re.match(r"[a-z][a-z0-9+.-]*:", target) or target.startswith("#"):
                    continue
                n += 1
                if not os.path.exists(os.path.join(d, target.split("#", 1)[0])):
                    problems.append(f"{os.path.relpath(path, ROOT)} -> {target}")
    return problems, f"{n} relative links"


def check_sources():
    problems = []
    for f in MANIFEST["file"]:
        if f["layer"] == "workflow":
            continue
        m = re.search(r"^- Sources: (.+)$", read("standard/" + f["path"]), re.M)
        if not m or not re.search(r"\d+\.\d+|decision|ADR \d+|interview", m.group(1)):
            problems.append(f"{f['id']}: no Sources line with a version or decision")
    return problems, f"{len(MANIFEST['file'])} files"


CHECKS = {"conflict": check_conflict, "dup": check_dup, "budget": check_budget, "links": check_links, "sources": check_sources}


def main():
    which = sys.argv[1] if len(sys.argv) > 1 else "all"
    names = list(CHECKS) if which == "all" else [which]
    failed = 0
    for name in names:
        problems, info = CHECKS[name]()
        print(f"{'FAIL' if problems else 'PASS'} {name}: {info}")
        for p in problems[:20]:
            print("  " + p)
        failed += bool(problems)
    sys.exit(1 if failed else 0)


if __name__ == "__main__":
    main()
