#!/usr/bin/env bash
# automations.sh — one smoke example per workflow (decision 26, 27): the generated Claude Code
# skills in a temporary project, each run once with `claude -p`, its output checked for the
# workflow's required structure. Personal account only; refuses in work mode. Cost: ~US$0.05 each.
set -euo pipefail
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
grep -qs 'mode = "work"' "${XDG_CONFIG_HOME:-$HOME/.config}/umbra/ai.toml" && { echo "refused: work mode"; exit 1; }
command -v claude >/dev/null || { echo "BLOCKED: claude not installed"; exit 1; }
W=$(mktemp -d); trap 'rm -rf "$W"' EXIT
cp -r "$ROOT/evals/fixtures/test-pytest/." "$W/"; rm -f "$W/check.sh" "$W/task.md"
mkdir -p "$W/.claude/skills"; cp -r "$ROOT"/adapters/claude/skills/umbra-* "$W/.claude/skills/"
mkdir -p "$W/.claude/rules"; cp "$ROOT"/adapters/claude/rules/umbra-*.md "$W/.claude/rules/"   # what `um ai setup` links for Claude Code
printf 'diff --git a/src/UserList.tsx b/src/UserList.tsx\n+export function UserList() {\n+  const [u, setU] = useState<any[]>([]);\n+  useEffect(() => { fetch("/api/users").then(r => r.json()).then(setU) }, []);\n+  return <ul>{u.map((x, i) => <li key={i} onClick={() => go(x)}>{x.name}</li>)}</ul>;\n+}\n' > "$W/change.diff"
cd "$W" && git init -q && git add -A && git -c user.email=t@example.com -c user.name=t commit -qm init
spent=0; fails=0
run() { # run <skill> <prompt> <check-command>; ONLY=a,b limits the skills
  [ -z "${ONLY:-}" ] || [[ ",$ONLY," == *",$1,"* ]] || return 0
  local out cost
  out=$(claude -p "Use the $1 skill. $2" --output-format json --allowedTools "Read,Edit,Write,Glob,Grep,Skill,Bash(uv run:*),Bash(git status:*),Bash(git log:*)" \
        --permission-mode acceptEdits --max-budget-usd 0.25 --model sonnet --effort low --setting-sources project 2>/dev/null || true)
  cost=$(python3 -I -c 'import sys,json; print(json.loads(sys.stdin.read() or "{}").get("total_cost_usd") or 0)' <<<"$out" 2>/dev/null || echo 0)
  python3 -I -c 'import sys,json; print(json.loads(sys.stdin.read() or "{}").get("result",""))' <<<"$out" > "$W/out-$1.txt" 2>/dev/null || true
  spent=$(python3 -I -c "print(round($spent + $cost, 4))")
  if (cd "$W" && eval "$3") >/dev/null 2>&1; then echo "  ok   $1 (\$$cost)"; else echo "  FAIL $1 (\$$cost)"; fails=$((fails + 1)); cp "$W/out-$1.txt" "${KEEP:-/tmp}/out-$1.txt" 2>/dev/null || true; fi
}
run umbra-plan "Plan: add a function deslugify(slug) to slug.py that turns 'hello-world' into 'Hello World'." "grep -q 'PLAN READY' out-umbra-plan.txt || grep -q 'PLAN READY' PLAN.md; grep -q 'Route: domain=' PLAN.md"
run umbra-review "Review the change in change.diff." "grep -qE 'FE-CORE-0[12]|FE-REACT-03' out-umbra-review.txt"
run umbra-tdd-loop "Behavior: given 'Ünïcode Title', when slugified, then 'unicode-title'. Test command: uv run --quiet --with pytest==9.2.0 pytest -q -p no:cacheprovider." "python3 -I -c 'import sys; sys.path.insert(0, \".\"); from slug import slugify; assert slugify(\"Ünïcode Title\")==\"unicode-title\"' && [ \$(grep -c '^def test_' test_slug.py) -ge 2 ]"
run umbra-write-tests "Write tests for slug.py." "[ \$(cat test_*.py | grep -c '^def test_\|^    def test_') -ge 3 ]"
run umbra-adr "Record the decision: slugs are ASCII-only, accents are transliterated. Directory docs/adr/." "f=\$(ls docs/adr/0*.md | head -1) && grep -q '## Context' \$f && grep -q '## Decision' \$f && grep -q '## Consequences' \$f && grep -q '## Revisit when' \$f"
run umbra-handoff "Write the handoff for this session." "grep -qi 'next step' HANDOFF.md && grep -qi 'git' HANDOFF.md"
run umbra-resume "Resume from HANDOFF.md." "grep -qiE 'state matches|difference|differs|matches' out-umbra-resume.txt"
run umbra-release "Prepare the release v0.1.0 of this project." "grep -q 'git tag' out-umbra-release.txt && ! git -C $W tag | grep -q ."
run umbra-gated-run "Write a gated-run prompt for: migrate slug.py to a package with a CLI." "grep -qi 'gate' out-umbra-gated-run.txt && grep -qiE 'stop condition' out-umbra-gated-run.txt || (ls *.md | xargs grep -qi 'stop condition')"
echo "automations: $fails failure(s), spent \$$spent"
exit $((fails > 0))
