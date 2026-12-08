#!/usr/bin/env python3
"""um ai — set up the AI-Standard for your agents, pick profiles, route plan tasks (ADR 0028).

  um ai setup [--agents claude,copilot,agy] [--profile NAME]
              [--work-email ADDR [--set-git-email]] [--yes]
  um ai init [REPO] [--agents …]      write the repo layer (detected stack) into REPO
  um ai status                        mode, agents, default profile, installed files, Ollaya
  um ai profile ls | show NAME | use NAME | edit [NAME] | cmd [NAME] | run [NAME] [-- ARGS]
  um ai route PLAN.md                 recommend an agent and profile for each `Route:` line
  um ai uninstall                     remove the links setup created

Config: ${XDG_CONFIG_HOME:-~/.config}/umbra/ai.toml and profiles.toml (copied from profiles/ on
first setup). The Mode is the environment's, as Umbra records it (`umbra mode`; ADR 0055): setup,
init and route need one, and only `umbra mode set` changes it. Nothing here sends data off the
machine; the tie-breaker is a local Ollaya.
"""
import json
import os
import re
import shutil
import subprocess
import sys
import tomllib
import urllib.error
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.realpath(__file__)))  # -I leaves the script's dir out
import umbra_mode  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
ADAPTERS = os.path.join(ROOT, "adapters")
HOME = os.path.expanduser("~")
CONF_DIR = os.path.join(os.environ.get("XDG_CONFIG_HOME") or os.path.join(HOME, ".config"), "umbra")
CONF = os.path.join(CONF_DIR, "ai.toml")
PROFILES = os.path.join(CONF_DIR, "profiles.toml")
ALL_AGENTS = ["claude", "copilot", "agy"]
WORK_AGENTS = tomllib.load(open(os.path.join(ROOT, "routing/rules.toml"), "rb"))["modes"]["work"]["agents"]
TARGETS = {  # global layer per agent: adapter subdir -> destination dir
    "claude": [("claude/rules", os.path.join(HOME, ".claude/rules")),
               ("claude/skills", os.path.join(HOME, ".claude/skills")),
               ("claude/agents", os.path.join(HOME, ".claude/agents"))],
    "agy": [("agy/rules", os.path.join(HOME, ".gemini/config/rules")),
            ("agy/skills", os.path.join(HOME, ".gemini/config/skills"))],
    "copilot": [],  # no user-level instruction file is documented: `um ai init` writes the repo files
}
EFFORTS = {"claude": ["low", "medium", "high", "xhigh", "max"], "agy": ["low", "medium", "high"], "copilot": [""]}
PERMS = ["acceptEdits", "auto", "bypassPermissions", "manual", "dontAsk", "plan"]


def die(msg, code=1):
    print(f"um ai: {msg}", file=sys.stderr)
    sys.exit(code)


def tty():
    return sys.stdin.isatty() and sys.stdout.isatty()


def ask(prompt, default=""):
    if not tty():
        return default
    try:
        answer = input(f"{prompt} [{default}]: ").strip()
    except EOFError:
        return default
    return answer or default


def choose(prompt, options, default=None, multi=False):
    """Numbered menu (no dependency); gum is not required. Returns one value or a list."""
    if not tty():
        return default
    print(prompt)
    for i, o in enumerate(options, 1):
        print(f"  {i}) {o}")
    hint = "numbers separated by commas" if multi else "a number"
    raw = ask(f"Choose {hint}", ",".join(str(options.index(d) + 1) for d in (default if multi else [default]) if d in options))
    picks = [options[int(x) - 1] for x in re.findall(r"\d+", raw) if 0 < int(x) <= len(options)]
    return picks if multi else (picks[0] if picks else default)


# --- config ----------------------------------------------------------------------------------
def toml_value(v):
    if isinstance(v, bool):
        return "true" if v else "false"
    if isinstance(v, list):
        return "[" + ", ".join(toml_value(x) for x in v) + "]"
    return json.dumps(v)


def write_toml(path, top, tables):
    lines = [f"{k} = {toml_value(v)}" for k, v in top.items()]
    for name, t in tables.items():
        lines += ["", f"[{name}]"] + [f"{k} = {toml_value(v)}" for k, v in t.items()]
    os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, "w", encoding="utf-8").write("# Written by `um ai`; edit with `um ai`.\n" + "\n".join(lines) + "\n")


def config():
    """ai.toml, with "mode" always the environment's Mode ("" when it has none), never ai.toml's own."""
    c = tomllib.load(open(CONF, "rb")) if os.path.exists(CONF) else {"agents": [], "profile": "build", "installed": []}
    try:
        c["mode"] = umbra_mode.read()
    except ValueError as e:
        die(str(e))
    return c


def need_mode(c):
    if not c["mode"]:
        die("this environment has no Mode: run `umbra mode set personal|work` (ADR 0055)")
    return c["mode"]


def save_config(c):
    write_toml(CONF, {k: v for k, v in c.items() if not isinstance(v, dict) and k != "mode"}, {})


def profiles():
    src = PROFILES if os.path.exists(PROFILES) else os.path.join(ROOT, "profiles/profiles.toml")
    return tomllib.load(open(src, "rb"))


def save_profiles(p):
    write_toml(PROFILES, {"default": p.get("default", "build")}, {f"profile.{n}": v for n, v in p["profile"].items()})


# --- setup -----------------------------------------------------------------------------------
def link(src, dst, installed):
    if os.path.islink(dst):
        if os.path.realpath(dst) == os.path.realpath(src):
            installed.append(dst)
            return "ok"
        if not os.path.realpath(dst).startswith(ROOT) and os.path.exists(dst):
            return "skip"
        os.remove(dst)
    elif os.path.exists(dst):
        return "skip"
    os.makedirs(os.path.dirname(dst), exist_ok=True)
    os.symlink(src, dst)
    installed.append(dst)
    return "new"


def clean_old_links():
    """Remove dangling links left by the pre-0.2 standard (toolkit/ai-standard)."""
    removed = 0
    for d in ("agents", "commands", "skills"):
        base = os.path.join(HOME, ".claude", d)
        if not os.path.isdir(base):
            continue
        for n in os.listdir(base):
            p = os.path.join(base, n)
            if os.path.islink(p) and "toolkit/ai-standard" in os.readlink(p) and not os.path.exists(p):
                os.remove(p)
                removed += 1
    return removed


def cmd_setup(args):
    c = config()
    opts = parse_opts(args, {"--agents", "--mode", "--profile", "--work-email"}, {"--yes", "--set-git-email"})
    mode = need_mode(c)
    if opts.get("--mode", mode) != mode:  # kept so older scripts fail loudly instead of changing the Mode
        die(f"this environment is in {mode} Mode; the Mode changes only with `umbra mode set {opts['--mode']}` (ADR 0055)")
    allowed = WORK_AGENTS if mode == "work" else ALL_AGENTS
    if "--agents" in opts:
        agents = [a for a in opts["--agents"].split(",") if a]
    else:
        agents = choose("Which agents do you use?", allowed, c.get("agents") or ["claude"], multi=True) or ["claude"]
    bad = [a for a in agents if a not in allowed]
    if bad:
        die(f"not allowed in {mode} mode: {', '.join(bad)} (work mode allows {', '.join(WORK_AGENTS)}, ADR 0007)")
    p = profiles()
    usable = [n for n, v in p["profile"].items() if v["agent"] in agents]
    profile = opts.get("--profile") or choose("Default profile?", usable, p.get("default") if p.get("default") in usable else usable[0])
    if profile not in usable:
        die(f"profile {profile} does not use one of {', '.join(agents)}")
    if not os.path.exists(PROFILES):
        save_profiles(p)
    installed, counts = [], {"new": 0, "ok": 0, "skip": 0}
    for agent in agents:
        for sub, dest in TARGETS[agent]:
            base = os.path.join(ADAPTERS, sub)
            for name in sorted(os.listdir(base)):
                r = link(os.path.join(base, name), os.path.join(dest, name), installed)
                counts[r] += 1
                if r == "skip":
                    print(f"  kept your file: {os.path.join(dest, name)} (not an Umbra link)")
    removed = clean_old_links()
    c.update({"agents": agents, "profile": profile, "installed": installed})
    email = opts.get("--work-email")
    if mode == "work" and not email and not opts.get("--yes"):
        email = ask("Company email for commits to company repos (stored only in ai.toml)", c.get("work_email", ""))
    if email:
        c["work_email"] = email
        if opts.get("--set-git-email") or (mode == "work" and ask(f"Set git user.email globally to {email}? (y/n)", "n") == "y"):
            subprocess.run(["git", "config", "--global", "user.email", email], check=True)
            print(f"  git user.email = {email}")
    save_config(c)
    print(f"um ai: mode {mode}, agents {', '.join(agents)}, profile {profile}; links: {counts['new']} new, "
          f"{counts['ok']} already there, {counts['skip']} kept; old links removed: {removed}")
    if "copilot" in agents:
        print("  Copilot reads instructions from each repo: run `um ai init <repo>` there.")
    if mode == "work":
        print("  Work mode: no MCP servers, no Ollaya call, vault read from work-readable/ only (ADR 0007).")


# --- init (repo layer) -----------------------------------------------------------------------
def detect(repo):
    stacks = set()
    pj = os.path.join(repo, "package.json")
    if os.path.exists(pj):
        try:
            d = json.load(open(pj))
        except ValueError:
            d = {}
        deps = {**d.get("dependencies", {}), **d.get("devDependencies", {})}
        for dep, s in {"react": "react", "next": "nextjs", "svelte": "svelte", "@sveltejs/kit": "sveltekit",
                       "@angular/core": "angular", "@analogjs/platform": "analog", "@nestjs/core": "nestjs",
                       "fastify": "fastify", "vitest": "vitest", "@playwright/test": "playwright"}.items():
            if dep in deps:
                stacks.add(s)
        if stacks & {"react", "nextjs", "svelte", "sveltekit", "angular", "analog"}:
            stacks.add("frontend-core")
        if stacks & {"nestjs", "fastify"} or "express" in deps:
            stacks |= {"node", "backend-core"}
    py = " ".join(open(os.path.join(repo, f)).read().lower() for f in ("pyproject.toml", "requirements.txt") if os.path.exists(os.path.join(repo, f)))
    if "django" in py:
        stacks |= {"django", "backend-core"}
    if "pytest" in py:
        stacks.add("pytest")
    jv = " ".join(open(os.path.join(repo, f)).read() for f in ("pom.xml", "build.gradle", "build.gradle.kts") if os.path.exists(os.path.join(repo, f)))
    if "spring-boot" in jv:
        stacks |= {"spring-boot", "backend-core"}
    if "junit" in jv.lower():
        stacks.add("junit")
    if os.path.isdir(os.path.join(repo, ".github/workflows")):
        stacks.add("github-actions")
    if any(os.path.exists(os.path.join(repo, f)) for f in ("Dockerfile", "compose.yml", "compose.yaml", "docker-compose.yml")):
        stacks.add("containers")
    if any(os.path.isdir(os.path.join(repo, f)) for f in ("charts", "k8s")):
        stacks.add("kubernetes")
    if os.path.exists(os.path.join(repo, ".env.example")):
        stacks.add("secrets")
    stacks.add("tdd")
    return sorted(stacks)


def stack_text(stacks):
    return ("# Umbra AI-Standard · this repo\n\nDetected stack: " + ", ".join(stacks) +
            ". Apply the matching Umbra rules for the files you touch; project instructions win over them "
            "(precedence: project > AI-Standard > global; safety and work-mode rules always hold).\n")


def put(path, text, written):
    if os.path.exists(path) and "Generated by tools/generate.py" not in open(path, encoding="utf-8").read() and "um ai init" not in open(path, encoding="utf-8").read():
        print(f"  kept your file: {path}")
        return
    os.makedirs(os.path.dirname(path), exist_ok=True)
    open(path, "w", encoding="utf-8").write(text)
    written.append(path)


def cmd_init(args):
    opts = parse_opts(args, {"--agents"}, set())
    repo = os.path.abspath(opts.get("_", ["."])[0])
    c = config()
    need_mode(c)
    agents = opts.get("--agents", ",".join(c.get("agents") or ["claude"])).split(",")
    if c.get("mode") == "work" and any(a not in WORK_AGENTS for a in agents):
        die("work mode allows only " + ", ".join(WORK_AGENTS))
    stacks = detect(repo)
    mark = "<!-- Written by um ai init (umbra/ai); re-run to update. -->\n"
    written = []
    if "claude" in agents:
        put(os.path.join(repo, ".claude/rules/umbra-stack.md"), mark + stack_text(stacks), written)
    if "copilot" in agents:
        glob_text = open(os.path.join(ADAPTERS, "copilot/copilot-instructions.md"), encoding="utf-8").read()
        put(os.path.join(repo, ".github/instructions/umbra-global.instructions.md"),
            '---\napplyTo: "**"\n---\n' + mark + glob_text + "\n" + stack_text(stacks), written)
        for s in stacks:
            src = os.path.join(ADAPTERS, f"copilot/instructions/umbra-{s}.instructions.md")
            put(os.path.join(repo, ".github/instructions", os.path.basename(src)), open(src, encoding="utf-8").read(), written)
        for sub in ("prompts", "agents"):
            for n in sorted(os.listdir(os.path.join(ADAPTERS, "copilot", sub))):
                put(os.path.join(repo, ".github", sub, n), open(os.path.join(ADAPTERS, "copilot", sub, n), encoding="utf-8").read(), written)
    if "agy" in agents:
        put(os.path.join(repo, ".agents/rules/umbra-stack.md"), "---\ntrigger: always_on\n---\n" + mark + stack_text(stacks), written)
    print(f"um ai init: {repo}: stack {', '.join(stacks)}; {len(written)} files written")
    for w in written:
        print("  " + os.path.relpath(w, repo))


# --- profiles --------------------------------------------------------------------------------
def launch(name, prof):
    a = prof["agent"]
    if a == "claude":
        cmd = ["claude"] + (["--model", prof["model"]] if prof.get("model") else []) + \
              (["--effort", prof["effort"]] if prof.get("effort") else []) + \
              (["--permission-mode", prof["permission_mode"]] if prof.get("permission_mode") else [])
        return cmd, ""
    if a == "agy":
        return ["agy"], f"then set the model in the selector and run /effort {prof.get('effort') or 'medium'}"
    return ["code", "."], "then pick the model in the Copilot chat"


def cmd_profile(args):
    p = profiles()
    sub = args[0] if args else "ls"
    name = args[1] if len(args) > 1 and not args[1].startswith("-") else config().get("profile") or p.get("default")
    if sub == "ls":
        current = config().get("profile") or p.get("default")
        for n, v in p["profile"].items():
            print(f"{'*' if n == current else ' '} {n:10} {v['agent']:8} model={v.get('model') or '(in tool)'} "
                  f"effort={v.get('effort') or '-'}  {v.get('use', '')}")
        return
    if name not in p["profile"]:
        die(f"no profile {name}; see `um ai profile ls`")
    prof = p["profile"][name]
    if sub == "show":
        for k, v in prof.items():
            print(f"{k} = {v}")
    elif sub == "use":
        c = config()
        c["profile"] = name
        save_config(c)
        print(f"default profile: {name}")
    elif sub == "cmd":
        cmd, note = launch(name, prof)
        print(" ".join(cmd) + (f"   # {note}" if note else ""))
    elif sub == "run":
        cmd, note = launch(name, prof)
        extra = args[args.index("--") + 1:] if "--" in args else []
        if note:
            print(f"um ai: {note}")
        os.execvp(cmd[0], cmd + extra)
    elif sub == "edit":
        if not tty():
            die(f"edit is interactive; or edit {PROFILES} by hand")
        while True:
            fields = ["agent", "model", "effort", "permission_mode", "use", "save and quit"]
            field = choose(f"Edit profile {name}:", [f"{f} = {prof.get(f, '')}" if f != "save and quit" else f for f in fields])
            if not field or field == "save and quit":
                break
            key = field.split(" = ")[0]
            if key == "agent":
                prof[key] = choose("agent", ALL_AGENTS, prof.get(key))
            elif key == "effort":
                prof[key] = choose("effort", EFFORTS[prof["agent"]], prof.get(key))
            elif key == "permission_mode" and prof["agent"] == "claude":
                prof[key] = choose("permission mode", PERMS, prof.get(key))
            else:
                prof[key] = ask(key, prof.get(key, ""))
        save_profiles(p)
        print(f"saved {PROFILES}")
    else:
        die(f"unknown: profile {sub}")


# --- routing ---------------------------------------------------------------------------------
def ollaya(task, candidates, p):
    base = os.environ.get("TYPESAFE_BASE_URL", "http://localhost:11435").rstrip("/")
    body = {"model": os.environ.get("TYPESAFE_DEFAULT_MODEL", "winnow:e4b"), "state": task,
            "questions": {"route": {"type": "choice", "instructions": "Which agent profile fits this plan task best?",
                                    "criteria": {c: p["profile"][c].get("use", c) for c in candidates}}}}
    req = urllib.request.Request(base + "/v1/systemone", json.dumps(body).encode(), {"Content-Type": "application/json"})
    if os.environ.get("TYPESAFE_API_KEY"):
        req.add_header("Authorization", "Bearer " + os.environ["TYPESAFE_API_KEY"])  # header name: verify
    try:
        with urllib.request.urlopen(req, timeout=2) as r:
            ans = json.load(r)["answers"]["route"]
        return (ans["choice"], ans.get("confidence")) if ans.get("choice") in candidates else None
    except (urllib.error.URLError, OSError, KeyError, ValueError):
        return None


def score(block, p, agents):
    rules = tomllib.load(open(os.path.join(ROOT, "routing/rules.toml"), "rb"))["rule"]
    pts = {n: 0 for n, v in p["profile"].items() if v["agent"] in agents}
    why = {n: [] for n in pts}
    for r in rules:
        if all(block.get(k) == v for k, v in r["when"].items()):
            for n, v in r["add"].items():
                if n in pts:
                    pts[n] += v
                    why[n].append(r["why"])
    return pts, why


def cmd_route(args):
    if not args:
        die("usage: um ai route PLAN.md")
    c, p = config(), profiles()
    need_mode(c)
    agents = c.get("agents") or ["claude"]
    if c.get("mode") == "work":
        agents = [a for a in agents if a in WORK_AGENTS]
    text = open(args[0], encoding="utf-8").read()
    heading = "task"
    for line in text.splitlines():
        if line.startswith("#"):
            heading = line.lstrip("#").strip()
        m = re.match(r"\s*Route:\s*(.+)$", line)
        if not m:
            continue
        block = dict(re.findall(r"(\w+)=([\w-]+)", m.group(1)))
        if block.get("mode") == "work" or c.get("mode") == "work":
            agents_here = [a for a in agents if a in WORK_AGENTS]
        else:
            agents_here = agents
        pts, why = score(block, p, agents_here)
        if not pts:
            print(f"{heading}: no profile for agents {', '.join(agents_here)}")
            continue
        top = max(pts.values())
        best = sorted(n for n, v in pts.items() if v == top)
        pick, how = (best[0], "rules") if len(best) == 1 else (None, "")
        if pick is None and c.get("mode") != "work" and block.get("mode") != "work":
            res = ollaya(f"{heading}. {m.group(1)}", best, p)
            if res:
                pick, how = res[0], f"tie broken by local decision model (confidence {res[1]})"
        if pick:
            cmd, note = launch(pick, p["profile"][pick])
            print(f"{heading}: {pick} ({how}: {'; '.join(why[pick]) or 'base'}) → {' '.join(cmd)}")
        else:
            print(f"{heading}: tie between {', '.join(best)} (score {top}); pick one: `um ai profile run <name>`")


# --- status / uninstall ----------------------------------------------------------------------
def cmd_status(_):
    c = config()
    links = [l for l in c.get("installed", []) if os.path.islink(l)]
    up = ollaya("status check", ["build"], {"profile": {"build": {"use": "check"}}}) is not None if c.get("mode") != "work" else False
    print(f"mode: {c['mode'] or 'none (umbra mode set personal|work)'}\nagents: {', '.join(c.get('agents', [])) or '(none: run um ai setup)'}\n"
          f"profile: {c.get('profile', '-')}\nlinks installed: {len(links)}\n"
          f"ollaya: {'reachable' if up else 'not used (work mode)' if c.get('mode') == 'work' else 'not reachable (ties are shown to you)'}")


def cmd_uninstall(_):
    c = config()
    n = 0
    for l in c.get("installed", []):
        if os.path.islink(l) and os.path.realpath(l).startswith(ROOT):
            os.remove(l)
            n += 1
    c["installed"] = []
    save_config(c)
    print(f"removed {n} links")


def parse_opts(args, valued, flags):
    out, i = {"_": []}, 0
    while i < len(args):
        a = args[i]
        if a in valued and i + 1 < len(args):
            out[a] = args[i + 1]
            i += 2
            continue
        if a in flags:
            out[a] = True
        elif a.startswith("--"):
            die(f"unknown option {a}")
        else:
            out["_"].append(a)
        i += 1
    if not out["_"]:
        out.pop("_")
    return out


def main():
    args = sys.argv[1:]
    cmds = {"setup": cmd_setup, "init": cmd_init, "profile": cmd_profile, "route": cmd_route,
            "status": cmd_status, "uninstall": cmd_uninstall}
    if not args or args[0] in ("-h", "--help", "help"):
        print(__doc__.strip())
        return
    if args[0] not in cmds:
        die(f"unknown command {args[0]}; see `um ai help`")
    cmds[args[0]](args[1:])


if __name__ == "__main__":
    main()
