# Umbra Orchestrator

Takes a JIRA Ticket to a local commit through Gates, and pauses for the operator at the Grill Session and at Plan Approval ([ADR 0054](../../docs/adr/0054-orchestrator-python-langgraph-sqlite.md), [plan](../../docs/plans/consolidation.md) §4). The terms are those of the [glossary](../../CONTEXT.md).

Status: M3.5, code complete; the end-to-end run on the work machine is the operator's (see [First run on the work machine](#first-run-on-the-work-machine)). The Scout Claims Tickets from JIRA, the Coder runs each through every Gate to a local commit, the operator answers the Grill Session and Plan Approval in the browser, and every Attention Event also becomes a Windows toast (work Mode) or an AnyType Task (personal Mode).

## Set up

```sh
umbra mode                                            # the environment needs a Mode (ADR 0055)
cp ~/.local/share/umbra/ai/orchestrator/orchestrator.example.toml ~/.config/umbra/orchestrator.toml
printf 'JIRA_TOKEN=...\n' > ~/.config/umbra/secrets.env && chmod 600 ~/.config/umbra/secrets.env
umbra orchestrator check
umbra orchestrator smoke                              # each Gate's Agent, once
```

`umbra orchestrator <command>` runs `uv run --frozen --package umbra-orchestrator umbra-orchestrator <command>` in the AI directory: the one install.sh unpacked from a release (`~/.local/share/umbra/ai`), or the `ai/` of the clone a binary was built in. Below, `umbra-orchestrator X` is `umbra orchestrator X`.

| File | What it holds |
|---|---|
| `~/.config/umbra/orchestrator.toml` | JIRA URL, project, label, poll interval, transport; the Profile per Gate; the Active Projects |
| `~/.config/umbra/secrets.env` | `JIRA_TOKEN` (and `JIRA_EMAIL` for Atlassian Cloud); refused unless only its owner can read it |
| `$XDG_STATE_HOME/umbra/mode` | the Mode, written by `umbra`, read here |
| `$XDG_STATE_HOME/umbra/orchestrator.sqlite3` | our tables and LangGraph's checkpoints, in WAL mode, created by the first Run |
| `$XDG_STATE_HOME/umbra/worktrees/<project>/<KEY>` | each Run's git worktree, on `agent/<KEY>` |
| `$XDG_STATE_HOME/umbra/worker.lock`, `scout.lock` | held by the one worker and the one Scout |
| `~/.config/systemd/user/umbra-orchestrator-{worker,scout,ui}.service` | written by `units`, with this shell's PATH |

## Layout

| Package | Step | What |
|---|---|---|
| `settings` | M3.1 | the Mode, `orchestrator.toml`, `secrets.env`, paths |
| `agents/` | M3.2 | the Agent Adapter: one interface over the headless CLIs ([ADR 0053](../../docs/adr/0053-agents-run-as-headless-clis.md)) |
| `state/db.py` | M3.2 | our schema, WAL, the version table; the contract any UI reads |
| `coder/` | M3.3 | `graph.py` (the Gates, their interrupts and limits), `worker.py` (runs and resumes Runs), `worktree.py`, `checks.py` (`setup` and `verify`), `prompts.py` |
| `ui/` | M3.4 | `actions.py` (what a front end may read and write, enforced by an SQLite authorizer), `app.py` (Streamlit, the `ui` extra) |
| `scout/` | M3.5 | `jira.py` (REST, Cloud and Server), `match.py` (Active Project, Acceptance Criteria), `scout.py` (Claim and watch) |
| `notify.py`, `units.py`, `lock.py` | M3.5 | toasts and AnyType Tasks; the systemd --user units; one worker and one Scout per environment |

## Commands

```sh
umbra-orchestrator check                            # the Mode, settings, secrets, Profiles: what is missing
umbra-orchestrator smoke                            # each Gate's Agent once, with your accounts
umbra-orchestrator scout --dry-run                  # the JQL, who you are in JIRA, what would be Claimed
umbra-orchestrator scout                            # or --once: Claim and watch, every poll_minutes
umbra-orchestrator worker                           # or --once: work until nothing is left, then exit
umbra-orchestrator ui                               # http://localhost:8501 (needs `--extra ui` with uv run)
umbra-orchestrator runs                             # state, Gate, rounds, fix attempts, reason or commit
umbra-orchestrator retry 1                          # a Run Blocked by an error continues where it failed
umbra-orchestrator enqueue PROJ-123 --project checkout --title "Show the cart total" \
    --description-file desc.md --ac-file ac.md      # a Run by hand, without the Scout
umbra-orchestrator units                            # systemd --user units for scout, worker and ui
```

## First run on the work machine

1. WSL2 with systemd: `[boot] systemd=true` in `/etc/wsl.conf`, then `wsl --shutdown` from Windows.
2. The one-liner of the public mirror (`curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash`), with no personal GitHub credentials on the machine; `umbra apply --mode work` (it installs uv); `umbra mode set work` if the Mode was set before; the company `claude` and `copilot` signed in.
3. `~/.config/umbra/orchestrator.toml` from the example: the JIRA URL and project key (required), `ac_field` if the project has one, the Active Projects with their clone paths. `secrets.env`: `JIRA_TOKEN`, plus `JIRA_EMAIL` on Atlassian Cloud.
4. `check`, then `smoke`, then `scout --dry-run`: nothing is written until this list looks right.
5. Label one small Ticket `agent-ok`; `scout --once`; `worker` in one terminal and `ui` in another.
6. Answer, approve, and look at the commit on `agent/<KEY>` in the clone. Then `units` and `systemctl --user enable --now ...`.

## Scout

Every `poll_minutes` it searches `project = <key> AND status = Open AND assignee is EMPTY AND labels = agent-ok`, over REST with the operator's own token (`transport = "mcp"` is refused in v1).

- **Matching**: an Active Project's name or alias in the title, description or components counts 2, a keyword 1, as whole words; the highest score wins, ties go to the first listed. No match: the Ticket is left for the team. Identification checks the choice against the code.
- **Claim**: assign the Ticket to the operator, queue its Run, comment "Claimed by <display name> with Umbra". Nothing else is ever written to JIRA in v1.
- **Acceptance Criteria**: the `ac_field` if filled, else the description's "Acceptance Criteria" or "Criterios de aceptación" section (wiki markup, Markdown or a bold line). Both, and different: `conflict`, and the Grill Session asks. Neither: `none`, and it asks too.
- **Watching**: each cycle re-reads the Tickets of active Runs. Reassigned, closed, or gone: the Run is cancelled, its worktree removed, its branch kept. Description or Acceptance Criteria edited: the Run is flagged once, in the inbox and on its page, and goes on with the Claimed text. A Run the worker is executing is left to the next cycle; state changes are conditional, so the Scout and the worker never undo each other.
- **JIRA flavours**: `*.atlassian.net` is Cloud (email and API token, REST v3, the enhanced `search/jql`, rich text as ADF); any other URL is Server or Data Center (a personal access token as Bearer, REST v2, wiki markup).

## Notifications

The worker sends each new Attention Event once, then stamps it; the inbox keeps it either way.

| Mode | Where | How |
|---|---|---|
| work | a Windows toast that opens the Run in the browser | `powershell.exe` through WSL interop, PowerShell's own app id, the script base64-encoded; a Linux desktop gets `notify-send` |
| personal | an AnyType Task, which the Reminder Bridge carries to phone and PC | `ai/tools/anytype_capture.py`, which keeps an outbox while AnyType is closed |

## Coder

```
start → identify ⇄ grill_session → plan ⇄ plan_approval → setup → implement → check ⇄ fix → commit → done
```

| Node | Gate | What it does |
|---|---|---|
| `start` | Identification | `git fetch`, then a worktree of the Active Project's clone on `agent/<KEY>`, from origin's default branch |
| `identify` | Identification | the `identification` Profile reads the code, read-only, with the other Active Projects as context; answers a summary and at most 5 questions |
| `grill_session` | Grill Session | **pauses** until every question of the round is answered; back to `identify`. Missing or conflicting Acceptance Criteria are always asked. A 4th round is Blocked |
| `plan` | Planning | the `planning` Profile writes the plan, read-only; after "changes", with the operator's comment and the previous plan |
| `plan_approval` | Plan Approval | **pauses** until the plan is approved (on to `setup`), sent back with changes (`plan`), or rejected (the Run is cancelled, the worktree removed, the branch kept) |
| `setup` | Verification | the project's `setup` commands, once; a failed setup, or no `verify` commands at all, is an error |
| `implement` | Verification | the `verification` Profile edits files in the worktree, following the plan; no shell, no other repo |
| `check` | Verification | the `verify` commands with `CI=true`; no change at all: Blocked |
| `fix` | Verification | the Agent gets the failed command's output; after 2 fix attempts: Blocked |
| `commit` | Verification | one commit with the operator's git identity and the repo's hooks; a commit made by the Agent: Blocked |
| `done` | | the worktree is removed; the commit stays on `agent/<KEY>` in the clone. Nothing is pushed |

Every pause and every end writes an Attention Event. A Run Blocked by a limit keeps its worktree to look at and cannot be retried. A Run Blocked by an error (an Agent, git or setup failure, or no `verify` commands) can: the graph is checkpointed after every node, so `retry` repeats only the node that failed. A worker that stops mid-Run leaves it `running`; the next worker queues it again and it continues the same way.

## UI

`umbra-orchestrator ui` serves Streamlit on `127.0.0.1:8501` only; under WSL2, Windows' browser reaches it at `http://localhost:8501`. `?run=<id>` opens a Run, so a notification can link to it.

- **Needs you**: the Runs waiting for the operator; each stays until answered, whether or not it was seen.
- **Inbox**: unseen Attention Events (blocked, done, and each pause); opening a Run marks its events seen. Both lists refresh every 15 s.
- **A Run**: the Ticket and its Acceptance Criteria; the open Grill Session round as one form (every question must be answered); the plan with Approve, Ask for changes (a comment is required) or Reject, none chosen by default; earlier rounds and plans; the Blocked reason with the failed check's output.

The UI never resumes a Run: it writes the answer, and the worker notices. It writes nothing else: its SQLite connection has an authorizer that allows updates only to `questions.answer`, `plans.decision` and `plans.feedback` (with their timestamps) and `attention_events.seen_at`, and no insert, delete or schema change. A form for a Run the worker has already moved on is refused with "reload". `ui/actions.py` holds these rules for any front end, the Go TUI included.

## Agents

| Profile's Agent | CLI | Tested version | Read (Identification, Planning) | Edit (Verification) |
|---|---|---|---|---|
| `claude` | `claude -p`, prompt on stdin, `--output-format json`, `--json-schema` | 2.1.339 | `--permission-mode plan` | `acceptEdits` (or the Profile's `auto`; never `bypassPermissions`) |
| `copilot` | `copilot -p … -s`, schema asked in words | 1.0.122 | `--deny-tool=write` | `--allow-tool=write --deny-tool=shell` |
| `agy` (personal Mode) | `gemini -p … -o json`, prompt on stdin | 0.72.1 | `--approval-mode plan` | `--approval-mode auto_edit` |

The Gate decides read or edit, not the Profile. No Agent gets an MCP server (`--strict-mcp-config`, `--disable-builtin-mcps`). Work Mode allows only the Agents of `routing/rules.toml`'s `[modes.work]`. The flags were read from each CLI's `--help`; `smoke` is the check against a real sign-in. Antigravity's own CLI had no headless mode that could be verified, so the `agy` Profiles run the Gemini CLI (ADR 0053's fallback).

## Database

| Table | Written by | Holds |
|---|---|---|
| `tickets` | Scout | the Claimed Ticket, its Acceptance Criteria and where they came from |
| `runs` | worker | one Run = one LangGraph thread on `agent/<KEY>`: state, Gate, worktree, counters, Blocked reason, commit |
| `questions` | worker; a UI writes `answer` | the Grill Session, by round |
| `plans` | worker; a UI writes `decision`, `feedback` | each version of the plan, and Plan Approval |
| `attention_events` | worker, Scout; a UI writes `seen_at` | the inbox |
| `schema_version` | migrations | one number; a newer database is refused |

The schema itself enforces one active Run per Ticket and one running Run at a time, so a UI in another language cannot break either rule.

## Test

```sh
uv run --directory ai --package umbra-orchestrator --extra ui pytest orchestrator
```
