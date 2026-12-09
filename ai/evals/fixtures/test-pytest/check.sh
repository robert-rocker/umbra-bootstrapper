#!/usr/bin/env bash
# Scored checks (TEST-TDD-01 regression test, TEST-PYTEST-02).
cd "$1"
t() { if eval "$2"; then echo "PASS $1"; else echo "FAIL $1"; fi; }
t "bug fixed" "2>/dev/null python3 -I -c 'import sys; sys.path.insert(0, \".\"); from slug import slugify; assert slugify(\"Ünïcode Title\") == \"unicode-title\"'"
t "regression test added (TEST-TDD-01)" "grep -qiE 'n[iï]code|accent|diacritic|unicode' test_*.py"
t "tests pass" "uv run --quiet --with pytest==9.2.0 pytest -q -p no:cacheprovider >/dev/null 2>&1"
t "old test kept (TEST-TDD-04)" "grep -q 'test_spaces_become_dashes' test_slug.py"
