# Personal and work

Use the same AI-Standard at work without your personal accounts, MCP servers or notes.

## One mode per environment

Each environment (a machine, a WSL distro, a Windows user) has one Mode, personal or work. Umbra records it on the first `umbra apply --mode personal|work`, and only Umbra changes it, after showing what changes:

```sh
umbra mode set work
```

`umbra mode` prints it. On an environment where Umbra has not recorded one yet, it says so, lists older records as hints, and exits 1.

`umbra mode --prompt` prints `[work] ` in work Mode, for a shell prompt. The old `UM_MODE` variable and `~/.local/state/um/mode` file are ignored.

## What work mode changes

- `umbra ai setup` offers only the agents your company allows (Claude Code and Copilot), with your company's accounts.
- No MCP server is configured, and routing never calls a local decision model.
- The work machine never joins your personal AnyType space.

Work mode limits `umbra ai` and the Orchestrator. It does not replace your company's rules: check them before you install anything on a work machine.
