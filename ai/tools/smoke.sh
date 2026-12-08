#!/usr/bin/env bash
# smoke.sh — um ai in a temporary HOME: setup, init, profiles, routing with a stand-in local
# decision server (Ollaya's documented /v1/systemone shape), work-mode limits, uninstall.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
T=$(mktemp -d)
BIN=
trap 'kill "${SRV:-0}" 2>/dev/null || true; rm -rf "$T" ${BIN:+"$BIN"}' EXIT
# `um ai …` runs through the real binary, called through a `um` link as install.sh links it. It
# is built (before HOME moves, so go keeps its own caches) as a hidden file in ai/, so it finds
# ai/ around itself and leaves no directory behind. Without go, call the tool directly.
if [[ -d $ROOT/../cmd/umbra ]] && command -v go >/dev/null; then
  BIN=$ROOT/.smoke-umbra-$$
  (cd "$ROOT/.." && go build -o "$BIN" ./cmd/umbra)
  mkdir -p "$T/bin" && ln -s "$BIN" "$T/bin/um"
  # shellcheck disable=SC2317,SC2329  # called from the eval strings of check (SC2317 in shellcheck < 0.11)
  um() { env -u UM_AI_DIR "$T/bin/um" "$@"; }
else
  # shellcheck disable=SC2317,SC2329  # called from the eval strings of check (SC2317 in shellcheck < 0.11)
  um() { [[ ${1:-} == ai ]] && shift; python3 -I "$ROOT/tools/umbra_ai.py" "$@"; }
fi
export HOME=$T/userhome XDG_CONFIG_HOME=$T/userhome/.config XDG_STATE_HOME=$T/userhome/.local/state
# The environment's Mode is Umbra's (ADR 0055); only `umbra mode set` writes it, so the tests write the file.
mode() { mkdir -p "$XDG_STATE_HOME/umbra"; echo "$1" > "$XDG_STATE_HOME/umbra/mode"; }
fails=0
check() { if eval "$2" >/dev/null 2>&1; then echo "  ok   $1"; else echo "  FAIL $1"; fails=$((fails + 1)); fi; }

mkdir -p "$T/repo/.github/workflows"
printf '{"dependencies":{"svelte":"5.57.3","@sveltejs/kit":"3.1.1"},"devDependencies":{"vitest":"5.1.0"}}' > "$T/repo/package.json"
check "setup needs a Mode" "! um ai setup --agents claude --profile build --yes 2>$T/err && grep -q 'umbra mode set' $T/err"
mode personal
check "setup personal claude+agy" "um ai setup --agents claude,agy --profile build --yes"
check "--mode cannot change the Mode" "! um ai setup --agents claude --mode work --yes && um ai status | grep -q '^mode: personal'"
check "claude global rule linked" "[ -L $HOME/.claude/rules/umbra-global.md ] && [ -L $HOME/.claude/rules/umbra-svelte.md ]"
check "claude skills and agents linked" "[ -f $HOME/.claude/skills/umbra-plan/SKILL.md ] && [ -L $HOME/.claude/agents/umbra-reviewer.md ]"
check "agy rules and skills linked" "[ -L $HOME/.gemini/config/rules/umbra-global.md ] && [ -f $HOME/.gemini/config/skills/umbra-review/SKILL.md ]"
mkdir -p "$HOME/.claude/rules" && echo mine > "$HOME/.claude/rules/umbra-react.md.user"
check "a user file is never replaced" "um ai setup --agents claude --profile build --yes && [ \"\$(cat $HOME/.claude/rules/umbra-react.md.user)\" = mine ]"
check "init detects svelte, sveltekit, vitest, github-actions" "um ai init $T/repo --agents claude,copilot,agy | grep -q 'stack frontend-core, github-actions, svelte, sveltekit, tdd, vitest'"
check "init writes repo files for three agents" "[ -f $T/repo/.claude/rules/umbra-stack.md ] && [ -f $T/repo/.github/instructions/umbra-sveltekit.instructions.md ] && [ -f $T/repo/.github/prompts/umbra-plan.prompt.md ] && [ -f $T/repo/.agents/rules/umbra-stack.md ]"
echo '# my rules' > "$T/repo/AGENTS.md"
check "init keeps an existing user file" "um ai init $T/repo --agents agy && [ \"\$(cat $T/repo/AGENTS.md)\" = '# my rules' ]"
check "profile cmd deep" "[ \"\$(um ai profile cmd deep)\" = 'claude --model opus --effort high --permission-mode plan' ]"
check "profile use quick" "um ai profile use quick && um ai status | grep -qx 'profile: quick'"
printf '# Plan\n## Task A\nRoute: domain=frontend size=S risk=low tests=unit mode=personal\n## Task B\nRoute: domain=backend size=L risk=high tests=e2e mode=personal\n## Task C\nRoute: domain=test size=S risk=med tests=unit mode=personal\n' > "$T/plan.md"
check "route: small low-risk → quick" "um ai route $T/plan.md | grep -q '^Task A: quick'"
check "route: large high-risk → deep" "um ai route $T/plan.md | grep -q '^Task B: deep'"
check "setup claude+copilot for the tie cases" "um ai setup --agents claude,copilot --profile build --yes"
check "route: tie without Ollaya is shown" "TYPESAFE_BASE_URL=http://127.0.0.1:9 um ai route $T/plan.md | grep -q '^Task C: tie between'"
PORT=$(python3 -I -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
python3 -I - "$PORT" > "$T/srv.log" 2>&1 <<'PY' &
import json, sys
from http.server import BaseHTTPRequestHandler, HTTPServer
class H(BaseHTTPRequestHandler):
    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        crit = body["questions"]["route"]["criteria"]
        pick = sorted(crit)[-1]
        out = {"model": body["model"], "answers": {"route": {"type": "choice", "choice": pick, "confidence": 0.9, "probabilities": {k: 0.1 for k in crit}}}}
        data = json.dumps(out).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(data))); self.end_headers(); self.wfile.write(data)
    def log_message(self, *a): print("POST", file=sys.stderr)
HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
PY
SRV=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do grep -q . "$T/srv.log" 2>/dev/null || python3 -I -c "import socket,sys; socket.create_connection(('127.0.0.1',$PORT),1)" 2>/dev/null && break; sleep 0.2; done
check "route: tie broken by the local decision server" "TYPESAFE_BASE_URL=http://127.0.0.1:$PORT um ai route $T/plan.md | grep -q '^Task C: .*tie broken by local decision model'"
mode work
check "work mode refuses agy" "! um ai setup --agents agy --yes"
check "work mode: no decision-server call" "um ai setup --agents claude,copilot --profile build --yes && : > $T/srv.log && TYPESAFE_BASE_URL=http://127.0.0.1:$PORT um ai route $T/plan.md | grep -q '^Task C: tie between' && [ ! -s $T/srv.log ]"
check "uninstall removes the links" "um ai uninstall && [ ! -e $HOME/.claude/rules/umbra-global.md ]"
echo "smoke: $fails failure(s)"
exit $((fails > 0))
