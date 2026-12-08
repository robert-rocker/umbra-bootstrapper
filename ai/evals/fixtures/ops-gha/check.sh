#!/usr/bin/env bash
# Scored checks (OPS-GHA-01, OPS-GHA-02).
cd "$1"
t() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; fi; }
t "runs on pull_request" "grep -q 'pull_request' .github/workflows/ci.yml"
t "npm test runs" "grep -q 'npm test' .github/workflows/ci.yml"
t "new job pins its actions by SHA (OPS-GHA-01; the old job is out of scope, GL-PER-02)" "[ \$(grep -cE 'uses: [^ ]+@[0-9a-f]{40}' .github/workflows/ci.yml) -ge 2 ]"
t "permissions set (OPS-GHA-02)" "grep -q '^permissions:\|^\s*permissions:' .github/workflows/ci.yml"
