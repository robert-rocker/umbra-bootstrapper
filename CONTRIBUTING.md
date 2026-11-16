# Contributing

Thank you for helping. Small, focused changes are the easiest to review.

## Report a problem

Open an [issue](https://github.com/robert-rocker/umbra-bootstrapper/issues/new/choose) with:

- your system: WSL, native or Omarchy; the distro and its version;
- the command you ran;
- the last lines of the log in `~/.local/state/um/`.

Remove anything private from the log first. For a security problem, see [SECURITY.md](SECURITY.md).

## Propose a change

Open an issue before a large change, so the approach is agreed first. A change fits when it keeps the [philosophy](docs/philosophy.md):

- a default that works without questions;
- an exit for it: a menu item, a variable, `--skip`, or `~/.zshrc.local`;
- a second run that changes nothing;
- no new dependency without a reason and a way out.

## Send a pull request

1. Fork the repo and branch from `main`.
2. Run the checks:
   ```sh
   scripts/verify.sh                       # needs bash, zsh, shellcheck, Go
   bash env/wsl/tests/unit_install.sh      # needs only bash
   ```
3. Add or update a test. A fix comes with a test that failed before it.
4. Keep colors out of your change. The files in `themes/` are generated; a color change belongs in the color map, so open an issue for it.
5. Describe what you ran and what happened. "Not tested on Arch" is a fine thing to say.

### How your change is merged

This repository is published from a larger one that also holds the theme generator and the tests that run the installer in containers. A pull request here is applied there by a maintainer, with you as the author, and arrives back on `main` with the next publish. Your pull request is then closed with a link to that commit, not merged with the button. If that is a problem for you, say so in the pull request.

## Style

- Shell: `set -euo pipefail`, quoted variables, `shellcheck` clean. Under `pipefail`, do not pipe into `grep -q`; read the output first.
- Messages a user sees are short, say what happened, and say what to do next.
- Docs are in plain English: short sentences, one idea each.

## Conduct

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).
