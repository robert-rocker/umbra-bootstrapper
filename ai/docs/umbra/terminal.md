# Working in the terminal

## Tab completion

```sh
source <(umbra completion zsh)     # in ~/.zshrc, after compinit
umbra completion fish | source     # in ~/.config/fish/config.fish
```

Both complete `umbra` and `um`: the commands with a description each, every command's flags (read from the flags the binary accepts, so they cannot drift), and the values of `--mode` and `--theme`. `umbra ai`'s own arguments are the AI-Standard tool's and are not completed.

## Help

`umbra help` lists every command; `umbra help <command>` or `umbra <command> -h` shows one command's flags. `umbra ai help` lists the AI-Standard tool's commands.

## A tag for the prompt

`umbra mode --prompt` prints `[work] ` in work Mode and nothing otherwise; it never fails, so a prompt can call it. In zsh, `ai/share/zsh/umbra.zsh` does the same without starting a process:

```sh
source <umbra clone>/ai/share/zsh/umbra.zsh
setopt prompt_subst
PROMPT='$(um_prompt_tag)'$PROMPT
```

## Check the setup

```sh
umbra doctor
```

One doctor for the whole of Umbra (ADR 0058): the platform, the package manager, git, mise and the work Mode's policy, then what the AI tools need: python (`umbra ai`), uv (the Orchestrator) and the Agent CLIs on PATH, only Claude Code and Copilot in work Mode. A missing AI tool is a warning: the environment engine works without them. `umbra doctor` exits 1 when a check fails, or when the environment has no Mode.
