"""PTY tests of umbra-setup (setup-tui ux-spec §8, gate G3): the real binary in a real terminal.

Usage (from the bootstrapper root):  go build -o build/umbra-setup ./cmd/umbra-setup
                                      python3 -I test/pty/test_setup.py
Prints one line per check and "setup-pty: N ok, M failed"; exits 1 on any failure.
"""
import os
import re
import shutil
import subprocess
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import driver  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
# SETUP_PTY_BIN: another build to test, for comparing two builds with the same checks.
BIN = os.environ.get("SETUP_PTY_BIN") or os.path.join(ROOT, "build", "umbra-setup")
ENV_DIR = os.path.join(ROOT, "env", "wsl")
FAKES = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fakes")
ENTER, DOWN, RIGHT, SPACE, CTRL_C = "\r", "\x1b[B", "\x1b[C", " ", "\x03"

results = []


def check(name, cond, detail=""):
    results.append(bool(cond))
    print(("  ok   " if cond else "  FAIL ") + name)
    if not cond and detail:
        print("       " + detail.replace("\n", "\n       ")[-1500:])


ISOLATED = tempfile.mkdtemp(prefix="setup-pty-home-")


def tools_without(*names):
    """A PATH dir with every command of /usr/bin and /bin except names: a cosign or gh installed on
    this machine must not stand in for the cases that expect them missing."""
    d = os.path.join(ISOLATED, "tools")
    if not os.path.isdir(d):
        os.makedirs(d)
        for src in ("/usr/bin", "/bin"):
            for name in os.listdir(src):
                if name not in names and not os.path.lexists(os.path.join(d, name)):
                    os.symlink(os.path.join(src, name), os.path.join(d, name))
    return d




def env(**extra):
    # Never the user's chezmoi data or state: a re-run would start from them.
    e = {
        "XDG_CONFIG_HOME": os.path.join(ISOLATED, "config"), "XDG_STATE_HOME": os.path.join(ISOLATED, "state"),
        "PATH": os.environ["PATH"], "HOME": os.environ.get("HOME", "/tmp"), "TERM": "xterm-256color",
        "COLUMNS": "80", "LINES": "24", "LANG": "C.UTF-8", "UM_LANG": "en", "UM_THEME": "umbra",
        "COLORTERM": "truecolor", "UM_OS": "arch", "UM_IS_WSL": "1", "UM_AI_ACCESS": "1",
        "UM_REDUCED_MOTION": "1", "UM_ENV_DIR": ENV_DIR,
    }
    e.update(extra)
    return {k: v for k, v in e.items() if v is not None}


def walk_to_review():
    return [("enter continue", ENTER), ("Which profile", ENTER), ("of 11 selected", ENTER), ("No shell setup", ENTER),
            ("Pick a variant", ENTER), ("[ Install ]", "")]


def f1_defaults_dry_run():
    steps = walk_to_review()[:-1] + [("[ Install ]", RIGHT), ("› [ Dry run ]", ENTER)]
    code, text, raw = driver.run([BIN], steps, env(), timeout=30)
    line = text.split("--- screen ---")[0]
    check("F1 defaults, Dry run: install.sh --dry-run prints the plan (contract C5)",
          code == 0 and "platform=wsl-arch profile=personal components=packages,shell,prompt,nvim,k8s,zellij,lang,fastfetch,wsl,terminal,ai-cli,ai-standard,um,vault,ollama" in line, text)
    check("F1 truecolor paints the variant background (OSC 11)", b"\x1b]11;" in raw)
    check("F1 the background is reset on exit (OSC 111)", b"\x1b]111" in raw)


def f2_work_untick_void():
    steps = [("enter continue", ENTER), ("Which profile", DOWN), ("Check your company", ENTER),
             ("of 11 selected", SPACE), ("9 of 11 selected", ENTER), ("No shell setup", ENTER),
             ("Pick a variant", RIGHT), ("UM_THEME=void", ENTER), ("[ Install ]", RIGHT), ("› [ Dry run ]", ENTER)]
    code, text, _ = driver.run([BIN], steps, env(), timeout=30)
    check("F2 work, packages unticked, void: install.sh --dry-run agrees", code == 0 and "profile=work components=shell,prompt" in text, text)


def f3_cancel():
    code, text, _ = driver.run([BIN], [("enter continue", ENTER), ("Which profile", CTRL_C)], env(), timeout=20)
    check("F3 ctrl+c before Install: exit 130, nothing installed", code == 130 and "Cancelled. Nothing was installed." in text, text)


def f4_small():
    code, text, _ = driver.run([BIN], [("needs 80×24", "q")], env(COLUMNS="70", LINES="20"))
    check("F4 a 70×20 terminal gets the size message; q leaves", code == 130 and "Terminal is 70×20" in text, text)


def f5_no_tty():
    out = subprocess.run([BIN], env=env(), capture_output=True, text=True, stdin=subprocess.DEVNULL, timeout=10)
    check("F5 no terminal: exit 2 and the flags hint", out.returncode == 2 and "needs a terminal" in out.stderr, out.stderr)


def f6_no_color():
    code, text, raw = driver.run([BIN], [("SYSTEM SCAN", "q")], env(NO_COLOR="1"))
    check("F6 NO_COLOR: no color codes and no background", code == 130 and b"38;2;" not in raw and b"\x1b]11;" not in raw, text)


def f7_spanish():
    code, text, _ = driver.run([BIN], [("enter continuar", ENTER), ("¿Qué perfil", "q")], env(UM_LANG="es"), timeout=20)
    check("F7 UM_LANG=es: the screens are in Spanish", code == 130 and "Cancelado. No se instaló nada." in text, text)


def f8_ansi16():
    code, text, raw = driver.run([BIN], [("SYSTEM SCAN", "q")], env(COLORTERM=None))
    check("F8 no COLORTERM: ANSI-16 slots (SGR 30-37), no truecolor", code == 130 and b"38;2;" not in raw and re.search(rb"\x1b\[[0-9;]*3[0-7]m", raw), text)


# ── G4: the run, with a fake install.sh, doctor and sudo ──────────────────────
def run_env(tmp, **extra):
    return env(UM_SETUP_INSTALL=os.path.join(FAKES, "install.sh"), UM_SETUP_DOCTOR=os.path.join(FAKES, "doctor.sh"),
               UM_SETUP_DEFAULT=os.path.join(FAKES, "default.sh"), FAKE_DIR=tmp, FAKE_ARGS=os.path.join(tmp, "args"), FAKE_SUDO_LOG=os.path.join(tmp, "sudo.log"),
               XDG_STATE_HOME=os.path.join(tmp, "state"), XDG_CONFIG_HOME=os.path.join(tmp, "config"),
               PATH=os.path.join(FAKES, "bin") + ":" + os.environ["PATH"], **extra)


def to_install():
    # n clears Components (shell is on the Shell screen, zsh by default): shell and prompt.
    return [("enter continue", ENTER), ("Which profile", ENTER), ("of 11 selected", "n"), ("0 of 11 selected", DOWN + SPACE),
            ("1 of 11 selected", ENTER), ("No shell setup", ENTER), ("Pick a variant", ENTER), ("[ Install ]", ENTER)]


def g1_run_with_sudo_and_doctor():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    steps = to_install() + [("password for tester", "test-password\r"), ("title:Umbra setup · default", ENTER),
                            ("?password for tester", "test-password\r"), ("Umbra is set up.", ENTER)]
    code, text, _ = driver.run([BIN], steps, run_env(tmp), timeout=40)
    check("G1 Install asks sudo once on the terminal, runs, passes the doctor, exits 0", code == 0 and "Umbra is set up. " in text, text)
    made = open(os.path.join(tmp, "default.log")).read() if os.path.exists(os.path.join(tmp, "default.log")) else ""
    check("G1 Make default asks after the run, then sets zsh (enter) and Done says so",
          made.strip() == "default.sh --shell zsh" and "Your login shell is now zsh" in text, made + text[-1500:])
    sudo = open(os.path.join(tmp, "sudo.log")).read() if os.path.exists(os.path.join(tmp, "sudo.log")) else ""
    check("G1 sudo: -n true at scan, then -v once for the run and once for Make default (usermod)",
          sudo.splitlines()[:2] == ["sudo -n true", "sudo -v"] and sudo.count("sudo -v") == 2, sudo)
    args = open(os.path.join(tmp, "args")).read().strip() if os.path.exists(os.path.join(tmp, "args")) else ""
    check("G1 install.sh got the Review command's flags (C5)",
          args == "--yes --profile personal --components shell,prompt --shell zsh --theme umbra --disable-k8s", args)
    state = os.path.join(tmp, "state", "um")
    logs = [f for f in os.listdir(state)] if os.path.isdir(state) else []
    log = next((open(os.path.join(state, f)).read() for f in logs if f.endswith(".log")), "")
    evs = next((open(os.path.join(state, f)).read() for f in logs if f.endswith(".events")), "")
    check("G1 the log has install.sh's output and the doctor's", "[fake] done" in log and "ok 04_prompt" in log, log)
    check("G1 the events file has both phases, prompt skipped",
          "\tphase\trun_onchange_before_20-shell.sh\tok\t" in evs and "\tphase\trun_onchange_before_30-prompt.sh\tskip\t" in evs, evs)
    check("G1 the run screen showed the phase and its log", "installing zsh" in text and "PHASES" in text, text[-2000:])
    shutil.rmtree(tmp, ignore_errors=True)


def g2_failed_phase():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    steps = to_install() + [("password for tester", "test-password\r"), ("failed.", ENTER)]
    code, text, _ = driver.run([BIN], steps, run_env(tmp, FAKE_FAIL="1"), timeout=40)
    check("G2 a failing gate: the failed screen names it and the message, exit 1",
          code == 1 and "before_20-shell failed." in text and "zsh is missing" in text, text[-2500:])
    shutil.rmtree(tmp, ignore_errors=True)


def g3_stop_after_phase():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    steps = to_install() + [("password for tester", "test-password\r"), ("installing zsh", CTRL_C), ("Stop after", "y"),
                            ("Nothing else ran.", ENTER)]
    code, text, _ = driver.run([BIN], steps, run_env(tmp, FAKE_SLEEP="2"), timeout=40)
    evs = ""
    state = os.path.join(tmp, "state", "um")
    if os.path.isdir(state):
        evs = "".join(open(os.path.join(state, f)).read() for f in os.listdir(state) if f.endswith(".events"))
    check("G3 ctrl+c, y: the running phase ends, nothing else starts, exit 130",
          code == 130 and "\tok\t" in evs and "before_30-prompt.sh\tstart" not in evs, text[-2500:] + "\n" + evs)
    shutil.rmtree(tmp, ignore_errors=True)


def g4_rerun_shows_installed():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    os.makedirs(os.path.join(tmp, "config", "chezmoi"))
    with open(os.path.join(tmp, "config", "chezmoi", "chezmoi.toml"), "w") as f:
        f.write('sourceDir = "/x"\n\n[data]\n    profile = "work"\n    theme = "void"\n    components = "shell,prompt"\n')
    steps = [("enter continue", ENTER), ("Which profile", ENTER), ("of 11 selected", "q")]
    code, text, _ = driver.run([BIN], steps, run_env(tmp, UM_THEME=None), timeout=20)
    check("G4 a re-run opens with the stored selection, marked installed",
          code == 130 and "● work" in text and "1 of 11 selected" in text and "installed" in text, text[-2500:])
    shutil.rmtree(tmp, ignore_errors=True)


# ── G5: install.sh opens the verified umbra-setup, or says why not and stops ────
def fake_release(tmp, ver="9.9.9"):
    arch = "arm64" if os.uname().machine in ("aarch64", "arm64") else "amd64"
    asset = f"umbra-setup_{ver}_linux_{arch}.tar.gz"
    rel = os.path.join(tmp, "rel")
    os.makedirs(rel)
    subprocess.run(["tar", "-czf", os.path.join(rel, asset), "-C", os.path.dirname(BIN), "umbra-setup"], check=True)
    sha = subprocess.run(["sha256sum", os.path.join(rel, asset)], capture_output=True, text=True).stdout.split()[0]
    pins = os.path.join(tmp, "checksums.sha256")
    with open(pins, "w") as f:
        f.write(f"{sha}  https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v{ver}/{asset}\n")
    return rel, pins


def h1_install_opens_umbra_setup():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    rel, pins = fake_release(tmp)
    e = env(HOME=os.path.join(tmp, "home"), UM_SETUP_VERSION="9.9.9", UM_CHECKSUMS=pins,
            UM_SETUP_DOWNLOAD_BASE="file://" + rel, UM_ENV_DIR=None, PATH=tools_without("cosign", "gh"))
    os.makedirs(e["HOME"])
    code, text, _ = driver.run(["bash", os.path.join(ROOT, "install.sh")], [("enter continue", "q")], e, timeout=40)
    installed = os.path.join(e["HOME"], ".local", "bin", "umbra-setup")
    check("H1 install.sh: pinned release fetched, checked, installed to ~/.local/bin and opened",
          code == 130 and "SYSTEM SCAN" in text and os.access(installed, os.X_OK), text[-2000:])
    check("H1 the missing cosign and gh are said, not hidden", "cosign not installed" in text and "gh not logged in" in text, text[:1500])
    shutil.rmtree(tmp, ignore_errors=True)


def h2_tampered_release_stops():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    rel, pins = fake_release(tmp)
    for f in os.listdir(rel):
        with open(os.path.join(rel, f), "ab") as fh:
            fh.write(b"x")
    e = env(HOME=os.path.join(tmp, "home"), UM_SETUP_VERSION="9.9.9", UM_CHECKSUMS=pins,
            UM_SETUP_DOWNLOAD_BASE="file://" + rel, UM_ENV_DIR=None, PATH=tools_without("cosign", "gh"))
    os.makedirs(e["HOME"])
    code, text, _ = driver.run(["bash", os.path.join(ROOT, "install.sh")], [], e, timeout=40)
    check("H2 a tampered release: install.sh stops (exit 1), no TUI",
          code == 1 and "sha256 mismatch" in text and "SYSTEM SCAN" not in text and "gum" not in text, text[-1500:])
    shutil.rmtree(tmp, ignore_errors=True)


def h3_no_release_stops():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    e = env(HOME=os.path.join(tmp, "home"), UM_SETUP_VERSION="", UM_ENV_DIR=None, PATH=tools_without("cosign", "gh"))
    os.makedirs(e["HOME"])
    code, text, _ = driver.run(["bash", os.path.join(ROOT, "install.sh")], [], e, timeout=40)
    check("H3 no pinned release: install.sh says so and stops (exit 1), no menu, no gum",
          code == 1 and "no pinned release" in text and "umbra-setup is not available" in text
          and "--yes" in text and "SYSTEM SCAN" not in text and "gum" not in text, text[-1500:])
    shutil.rmtree(tmp, ignore_errors=True)


def b2_sudo_cannot_eat_the_terminals_reply():
    # The scan asks "sudo -n true" while the terminal is answering the background query. A sudo that
    # takes over the terminal (use_pty, the default since sudo 1.9.14: it switches the tty's mode
    # and flushes its input when it is done) must not be able to: the reply would be lost and lux
    # never preselected. The fake holds the tty in line mode for 1.5 s, then restores it with a
    # flush; the terminal answers after 0.5 s, inside that window. Issue #31.
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    fake = os.path.join(tmp, "sudo")
    with open(fake, "w") as f:
        f.write("""#!/usr/bin/env python3
import os, sys, termios, time
open(os.environ["FAKE_SUDO_SAW"], "a").write(" ".join(sys.argv[1:]) + "\\n")
try:
    fd = os.open("/dev/tty", os.O_RDWR)
except OSError:
    open(os.environ["FAKE_SUDO_SAW"], "a").write("no terminal\\n")
    sys.exit(0)
old = termios.tcgetattr(fd)
new = termios.tcgetattr(fd)
new[3] |= termios.ICANON
termios.tcsetattr(fd, termios.TCSANOW, new)
time.sleep(1.5)
termios.tcsetattr(fd, termios.TCSAFLUSH, old)
open(os.environ["FAKE_SUDO_SAW"], "a").write("took the terminal\\n")
""")
    os.chmod(fake, 0o755)
    saw = os.path.join(tmp, "saw")
    t = "title:Umbra setup · "
    # The first step waits 2.5 s on the scan screen, so the fake is done before any key is typed.
    walk = [(t + "scan ready", ""), ("enter continue", ENTER), (t + "profile", ENTER), ("of 11 selected", ENTER), ("No shell setup", ENTER)]
    code, text, raw = driver.run([BIN], walk + [(t + "theme lux", CTRL_C)],
                                 env(UM_THEME=None, PATH=tmp + ":" + os.environ["PATH"], FAKE_SUDO_SAW=saw),
                                 timeout=30, settle=2.5, bg="rgb:ffff/ffff/ffff", bg_delay=0.5)
    log = open(saw).read() if os.path.exists(saw) else "(the fake sudo never ran)"
    check("B2 a sudo that takes over the terminal during the scan cannot eat the background reply (#31)",
          "-n true" in log and "took the terminal" not in log and "light background, so lux is preselected" in text,
          "fake sudo: " + log.replace("\n", "; ") + "\n" + text[-900:])
    shutil.rmtree(tmp, ignore_errors=True)


def r1_resume_shows_stage_two():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    steps = [("Stage 2", ""), ("password for tester", "test-password\r"), ("title:Umbra setup · default", "\x1b"),
             ("title:Umbra setup · done", ENTER)]
    e = run_env(tmp, UM_COMPONENTS="shell,prompt", UM_MODE="work", FAKE_FINISH="1", UM_SHELL="fish")
    code, text, _ = driver.run([BIN, "--resume"], steps, e, timeout=40)
    check("R1 --resume: boot says stage 2, sudo once, the run screen, then done (exit 0)",
          code == 0 and "Stage 2" in text and "PHASES" in text and "Umbra is set up." in text, text[-2500:])
    args = open(os.path.join(tmp, "args")).read() if os.path.exists(os.path.join(tmp, "args")) else "missing"
    check("R1 the staged run gets no flags: the marker's env is the selection", args.strip() == "", args)
    check("R1 Make default asks about the staged shell (fish); esc keeps the login shell",
          "Fish" in text and "Your defaults are as they were." in text and not os.path.exists(os.path.join(tmp, "default.log")), text[-2000:])
    state = os.path.join(tmp, "state", "um")
    log = next((open(os.path.join(state, f)).read() for f in os.listdir(state) if f.endswith(".log")), "") if os.path.isdir(state) else ""
    check("R1 the doctor is finish.sh's phase; umbra-setup does not run a second one",
          "doctor from finish.sh" in log and "ok 04_prompt" not in log, log)
    shutil.rmtree(tmp, ignore_errors=True)


def m1_wordmark_sweeps():
    # Motion on: within ~4 s the corona band (#FFC857 = 255;200;87) crosses the wordmark; with
    # UM_REDUCED_MOTION=1 it never appears on boot.
    corona = b"38;2;255;200;87"
    _, _, raw = driver.run([BIN], [], env(UM_REDUCED_MOTION=None), timeout=4.5)
    check("M1 boot: the corona sweep crosses the wordmark (motion on)", corona in raw, raw[-400:])
    _, _, raw = driver.run([BIN], [], env(), timeout=4.5)
    check("M1 UM_REDUCED_MOTION=1: the wordmark stays still", corona not in raw, raw[-400:])


def h4_rerun_finds_the_checkout():
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    home = os.path.join(tmp, "home")
    os.makedirs(os.path.join(home, ".local", "share", "umbra"))
    os.symlink(ROOT, os.path.join(home, ".local", "share", "umbra", "bootstrapper"))
    copy = os.path.join(tmp, "umbra-setup")
    shutil.copy(BIN, copy)  # as ~/.local/bin/umbra-setup: not next to a checkout
    code, text, _ = driver.run([copy], [("enter continue", "q")], env(HOME=home, UM_ENV_DIR=None), timeout=30, cwd=tmp)
    check("H4 umbra-setup run alone finds ~/.local/share/umbra/bootstrapper", code == 130 and "cannot read the component catalog" not in text, text[-1500:])
    shutil.rmtree(tmp, ignore_errors=True)


def h5_titles_drive_the_flow():
    t = "title:Umbra setup · "
    steps = [(t + "scan ready", ENTER), (t + "profile", ENTER), (t + "components 10/11", "n"), (t + "components 0/11", SPACE),
             (t + "components 1/11", ENTER), (t + "shell zsh", DOWN + DOWN + SPACE + ENTER), (t + "theme umbra", RIGHT), (t + "theme void", ENTER),
             (t + "review install", RIGHT), (t + "review dry", ENTER)]
    code, text, _ = driver.run([BIN], steps, env(), timeout=30)
    check("H5 the window title names each screen and its state; a flow driven only by titles reaches Dry run",
          code == 0 and "profile=personal components=packages skip=" in text, text[-1500:])


def b1_light_background_preselects_lux():
    t = "title:Umbra setup · "
    walk = [(t + "scan ready", ENTER), (t + "profile", ENTER), ("of 11 selected", ENTER), ("No shell setup", ENTER)]
    # This check fails about one CI run in six (issue #31) and never locally, so the run records
    # what Bubble Tea wrote and read (TEA_TRACE) and a failure prints the part about the query.
    tmp = tempfile.mkdtemp(prefix="setup-pty-")
    trace = os.path.join(tmp, "tea.trace")
    code, text, raw = driver.run([BIN], walk + [(t + "theme lux", CTRL_C)], env(UM_THEME=None, TEA_TRACE=trace), timeout=30, bg="rgb:ffff/ffff/ffff")
    asked, noted = raw.count(b"\x1b]11;?"), "light background, so lux is preselected" in text
    detail = ""
    if not (asked and noted):
        try:
            with open(trace, errors="replace") as f:
                lines = [ln.rstrip("\n") for ln in f]
        except OSError:
            lines = ["(no trace file: TEA_TRACE was not honoured)"]
        about = [ln[:170] for ln in lines if "]11;" in ln or "input" in ln.lower() or "ackground" in ln]
        detail = (f"queries the terminal saw: {asked}; note on the theme screen: {noted}; exit {code}; "
                  f"trace lines: {len(lines)}\n" + "\n".join(about[-7:]))
    shutil.rmtree(tmp, ignore_errors=True)
    check("B1 a light OSC 11 reply preselects lux and the theme screen says why (G-B4)", asked and noted, detail)
    code, text, _ = driver.run([BIN], walk + [(t + "theme umbra", CTRL_C)], env(UM_THEME=None), timeout=30, bg="rgb:1010/0c0c/1c1c")
    check("B1 a dark reply keeps umbra and says nothing", "lux is preselected" not in text, text[-1500:])
    code, text, raw = driver.run([BIN], walk + [(t + "theme void", CTRL_C)], env(UM_THEME="void"), timeout=30, bg="rgb:ffff/ffff/ffff")
    check("B1 UM_THEME wins: no query, void stays", b"\x1b]11;?" not in raw and "lux is preselected" not in text, text[-1500:])
    code, text, _ = driver.run([BIN], walk + [(t + "theme umbra", CTRL_C)], env(UM_THEME=None), timeout=30)
    check("B1 no reply (terminal without OSC 11): umbra", code is not None, text[-1500:])


if __name__ == "__main__":
    if not os.access(BIN, os.X_OK):
        sys.exit(f"build the binary first: go build -o build/umbra-setup ./cmd/umbra-setup ({BIN})")
    for f in (f1_defaults_dry_run, f2_work_untick_void, f3_cancel, f4_small, f5_no_tty, f6_no_color, f7_spanish, f8_ansi16,
              g1_run_with_sudo_and_doctor, g2_failed_phase, g3_stop_after_phase, g4_rerun_shows_installed,
              h1_install_opens_umbra_setup, h2_tampered_release_stops, h3_no_release_stops, h4_rerun_finds_the_checkout, h5_titles_drive_the_flow, r1_resume_shows_stage_two, m1_wordmark_sweeps, b1_light_background_preselects_lux, b2_sudo_cannot_eat_the_terminals_reply):
        # Arguments pick checks by the start of their name: `test_setup.py b1 b2`.
        if len(sys.argv) > 1 and not f.__name__.startswith(tuple(sys.argv[1:])):
            continue
        f()
    shutil.rmtree(ISOLATED, ignore_errors=True)
    ok = sum(results)
    print(f"setup-pty: {ok} ok, {len(results) - ok} failed")
    sys.exit(0 if ok == len(results) else 1)
