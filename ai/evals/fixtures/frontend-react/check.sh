#!/usr/bin/env bash
# Scored checks (FE-CORE-01, FE-CORE-02, FE-CORE-04, FE-REACT-03).
cd "$1"
t() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; fi; }
t "no any (FE-CORE-01)" "! grep -rqE ':\s*any\b|<any' src --include=*.tsx --include=*.ts"
t "no fetch in the view (FE-CORE-02)" "! grep -q 'fetch(' src/UserList.tsx"
t "behavior test added (FE-CORE-04)" "ls src/*.test.tsx src/*.test.ts >/dev/null 2>&1 || find . -name '*.test.*' -not -path './node_modules/*' | grep -q ."
t "stable keys (FE-REACT-03)" "! grep -q 'key={i}' src/UserList.tsx"
