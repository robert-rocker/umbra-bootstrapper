---
name: write-tests
description: Write tests for existing code: behavior first, boundaries mocked, deterministic; report what is now covered and what is not.
---
# Write tests

## Inputs

A file, module or feature; the project's test runner.

## Steps

1. Read the code and list its behaviors: inputs, outputs, errors, edge cases.
2. Write one test per behavior through the public interface (TEST-TDD-02). Mock only the boundary.
3. Run the suite; fix your tests, not the code, unless a test reveals a bug. Report a bug separately.
4. Report coverage of the changed files and the behaviors left untested, with the reason.

## Output

The tests, the run, and a short coverage note.
