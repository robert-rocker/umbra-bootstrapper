#!/usr/bin/env python3
"""Before/after evals of the AI-Standard (decisions 28, 29; ADR 0028).

Usage: python3 -I tools/evals.py [--dry-run] [--agent claude|agy] [--profile NAME] [--fixture NAME]…
                                 [--max-usd 5] [--max-tokens 1000000]

For each fixture in evals/fixtures/<name>/ (task.md, files, check.sh):
  before  the agent runs the task in a temporary copy with no Umbra files;
  after   the same, with the standard's project layer (global rule + the rules whose globs match
          the fixture's files) in .claude/rules/ (Claude Code) or .agents/rules/ (Antigravity).
check.sh scores the result (PASS/FAIL lines). Results go to evals/results/<date>.tsv.

Personal accounts only: refuses in work mode, never calls Copilot. Stops before a run would go
over the token or dollar cap (estimated from the runs so far).
"""
import datetime
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import tomllib

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.join(ROOT, "tools"))
import check  # noqa: E402  (glob matching shared with the checks)
import umbra_mode  # noqa: E402

FIX = os.path.join(ROOT, "evals/fixtures")
MANIFEST = tomllib.load(open(os.path.join(ROOT, "standard/manifest.toml"), "rb"))
TOOLS = "Read,Edit,Write,Glob,Grep"


def opts():
    a, o = sys.argv[1:], {"fixture": [], "agent": "claude", "profile": "quick", "max-usd": 5.0, "max-tokens": 1_000_000}
    i = 0
    while i < len(a):
        k = a[i].lstrip("-")
        if k == "dry-run":
            o["dry-run"] = True
        elif k == "fixture":
            o["fixture"].append(a[i + 1]); i += 1
        elif k in ("agent", "profile"):
            o[k] = a[i + 1]; i += 1
        elif k in ("max-usd", "max-tokens"):
            o[k] = float(a[i + 1]); i += 1
        else:
            sys.exit(f"unknown option {a[i]}")
        i += 1
    return o


def mode():
    """The environment's Mode, as Umbra records it (ADR 0055); evals need one."""
    return umbra_mode.require("evals")


def project_layer(work, agent):
    files = [os.path.relpath(os.path.join(d, n), work) for d, _, ns in os.walk(work) for n in ns
             if not re.search(r"/\.(git|claude|agents)(/|$)", d)]
    loaded = [f for f in MANIFEST["file"] if f["layer"] == "path"
              and any(check.glob_re(g).match(p) for g in f["globs"] for p in files)]
    if agent == "claude":
        dest, src = os.path.join(work, ".claude/rules"), os.path.join(ROOT, "adapters/claude/rules")
    else:
        dest, src = os.path.join(work, ".agents/rules"), os.path.join(ROOT, "adapters/agy/rules")
    os.makedirs(dest)
    names = ["umbra-global.md"] + [f"umbra-{f['id']}.md" for f in loaded]
    for n in names:
        shutil.copy(os.path.join(src, n), dest)
    return [n[6:-3] for n in names]


def run_agent(agent, prof, work, task, max_usd):
    if agent == "claude":
        cmd = ["claude", "-p", task, "--output-format", "json", "--allowedTools", TOOLS,
               "--permission-mode", "acceptEdits", "--max-budget-usd", f"{max_usd:.2f}",
               "--model", prof["model"], "--effort", prof["effort"], "--setting-sources", "project"]
    else:
        cmd = ["agy", "-p", task]  # model and effort are set in the tool (Antigravity docs)
    r = subprocess.run(cmd, cwd=work, capture_output=True, text=True, timeout=900)
    usd, tok = 0.0, 0
    if agent == "claude":
        try:
            out = json.loads(r.stdout)
            usd = float(out.get("total_cost_usd") or 0)
            u = out.get("usage") or {}
            tok = sum(int(u.get(k) or 0) for k in ("input_tokens", "output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"))
        except ValueError:
            pass
    return r.returncode, usd, tok


def score(fixture, work):
    out = subprocess.run(["bash", os.path.join(FIX, fixture, "check.sh"), work], capture_output=True, text=True).stdout
    lines = [l for l in out.splitlines() if l.startswith(("PASS", "FAIL"))]
    return sum(l.startswith("PASS") for l in lines), len(lines), [l[5:] for l in lines if l.startswith("FAIL")]


def main():
    o = opts()
    if mode() == "work":
        sys.exit("evals refuse to run in work mode (decision 28: personal accounts only)")
    if o["agent"] not in ("claude", "agy"):
        sys.exit("evals run only with personal Claude Code or Antigravity (decision 28)")
    if not o.get("dry-run") and not shutil.which(o["agent"]):
        sys.exit(f"BLOCKED: {o['agent']} not installed" + (" (install: curl -fsSL https://antigravity.google/cli/install.sh | bash)" if o["agent"] == "agy" else ""))
    prof = tomllib.load(open(os.path.join(ROOT, "profiles/profiles.toml"), "rb"))["profile"][o["profile"]]
    fixtures = o["fixture"] or sorted(os.listdir(FIX))
    spent_usd, spent_tok, rows, runs = 0.0, 0, [], 0
    for fx in fixtures:
        task = open(os.path.join(FIX, fx, "task.md")).read().strip()
        for phase in ("before", "after"):
            if runs and (spent_usd / runs * (runs + 1) > o["max-usd"] or spent_tok / runs * (runs + 1) > o["max-tokens"]):
                print(f"stop: the next run would exceed the cap (spent ${spent_usd:.2f}, {spent_tok} tokens)")
                break
            with tempfile.TemporaryDirectory() as tmp:
                work = os.path.join(tmp, fx)
                shutil.copytree(os.path.join(FIX, fx), work, ignore=shutil.ignore_patterns("check.sh", "task.md"))
                rules = project_layer(work, o["agent"]) if phase == "after" else []
                if o.get("dry-run"):
                    p, n, fails = score(fx, work)
                    rc, usd, tok = 0, 0.0, 0
                else:
                    per_run = max(0.05, (o["max-usd"] - spent_usd) / max(1, 2 * len(fixtures) - runs))
                    rc, usd, tok = run_agent(o["agent"], prof, work, task, per_run)
                    p, n, fails = score(fx, work)
                runs += 1
                spent_usd += usd
                spent_tok += tok
                rows.append([fx, phase, o["agent"], o["profile"], str(p), str(n), f"{usd:.4f}", str(tok), str(rc), ",".join(rules), "; ".join(fails)])
                print(f"{fx:16} {phase:6} {p}/{n}  ${usd:.3f}  {tok} tok  rc={rc}  {'; '.join(fails)}")
    os.makedirs(os.path.join(ROOT, "evals/results"), exist_ok=True)
    path = os.path.join(ROOT, f"evals/results/{datetime.date.today()}-{o['agent']}{'-dry' if o.get('dry-run') else ''}.tsv")
    with open(path, "w") as f:
        f.write("fixture\tphase\tagent\tprofile\tpass\tchecks\tusd\ttokens\trc\trules_loaded\tfailed\n")
        f.writelines("\t".join(r) + "\n" for r in rows)
    b = sum(int(r[4]) for r in rows if r[1] == "before"), sum(int(r[5]) for r in rows if r[1] == "before")
    a = sum(int(r[4]) for r in rows if r[1] == "after"), sum(int(r[5]) for r in rows if r[1] == "after")
    print(f"before {b[0]}/{b[1]} · after {a[0]}/{a[1]} · spent ${spent_usd:.2f}, {spent_tok} tokens · {os.path.relpath(path, ROOT)}")


if __name__ == "__main__":
    main()
