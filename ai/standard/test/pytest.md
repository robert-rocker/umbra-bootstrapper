# pytest

- Scope: `**/test_*.py`, `**/*_test.py`, `conftest.py`, `pyproject.toml` `[tool.pytest.ini_options]`.
- Sources: pytest 9.2.0 (https://pypi.org/pypi/pytest/json, fetched 2026-11-03); reference docs https://docs.pytest.org (not fetched).

## Reject the PR

- **TEST-PYTEST-01** (pytest-fixtures) Shared setup is a fixture with the narrowest scope that works; no module-level state shared between tests.
- **TEST-PYTEST-02** (pytest-params) Cases that differ only in data use `@pytest.mark.parametrize` with ids.

## Verify

- `pytest -q` passes; with `pytest-randomly` or `-p no:cacheprovider` the order does not matter.
