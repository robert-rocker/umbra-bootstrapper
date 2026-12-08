# How these pages are written

These pages, `umbra`'s messages and its command descriptions follow the voice rules of the Umbra Design System (a private design file, named here, not linked). In short:

- Plain, exact, calm. Short declarative sentences, sentence case in headings and buttons.
- No exclamation marks, no hype, no `simply` or `just`. Facts over promises.
- Every default names its exit (`UM_AI_DIR`, `--mode`).
- Commands are shown in code blocks, never paraphrased. Output shown under a command is copied from a real run.
- Private repositories are named, never linked.

The root's `scripts/verify.sh` resolves every relative link in them. The examples are no longer run as tests: the `um` core and its docs test were retired with ADR 0058.
