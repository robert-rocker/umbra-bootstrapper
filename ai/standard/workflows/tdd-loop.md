---
name: tdd-loop
description: Implement a behavior test-first: write a failing test, make it pass with the smallest change, refactor, repeat.
---
# TDD loop

## Inputs

One behavior, stated as "given … when … then …", and the test command.

## Steps

1. Write one test for the behavior. Run it. It must fail for the expected reason; show the failure.
2. Make the smallest change that passes it. Run the whole affected suite.
3. Refactor with the suite green. Run it again.
4. Repeat for the next behavior. Commit after each green step if the user asked for commits.

Rules: TEST-TDD-01 to TEST-TDD-05 apply. Never weaken or delete a test to get green.

## Output

The test, the change, and the three runs (red, green, green after refactor) with their commands.
