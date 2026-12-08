import json
import subprocess
from pathlib import Path

import pytest

from umbra_orchestrator import agents
from umbra_orchestrator.agents import Access, AgentError, Request

SCHEMA = {"type": "object", "properties": {"enough": {"type": "boolean"}}, "required": ["enough"]}


class FakeRun:
    """Stands in for subprocess.run: records the call, answers with a canned process."""

    def __init__(self, stdout="", returncode=0, stderr="", raises=None):
        self.stdout, self.returncode, self.stderr, self.raises = stdout, returncode, stderr, raises
        self.calls = []

    def __call__(self, argv, **kw):
        self.calls.append((argv, kw))
        if self.raises:
            raise self.raises
        return subprocess.CompletedProcess(argv, self.returncode, self.stdout, self.stderr)


def req(tmp_path, access=Access.READ, schema=None, **kw):
    return Request(prompt="Read the Ticket and say whether the context is enough.", cwd=tmp_path, access=access,
                   schema=schema, **kw)


# --- Profiles and the Mode --------------------------------------------------------------------

def test_profiles_come_from_the_ai_standard(env):
    p = agents.load_profiles()
    assert p["deep"].agent == "claude" and p["deep"].model == "opus" and p["deep"].effort == "high"
    assert p["copilot"].agent == "copilot"


def test_the_users_copy_of_profiles_wins(env):
    (env.config / "profiles.toml").write_text('default = "x"\n[profile.x]\nagent = "copilot"\nmodel = "m1"\n')
    assert agents.load_profiles()["x"].model == "m1"


def test_work_mode_allows_only_claude_and_copilot(env):
    assert agents.allowed_agents("work") == {"claude", "copilot"}
    assert {"claude", "copilot", "agy"} <= agents.allowed_agents("personal")
    with pytest.raises(AgentError, match="not allowed in work Mode"):
        agents.resolve("agy-deep", "work")
    _prof, agent = agents.resolve("agy-deep", "personal")
    assert agent.cli == "gemini"  # agy has no verified headless mode: the Gemini CLI stands in (ADR 0053)


def test_an_unknown_profile_names_the_list_command(env):
    with pytest.raises(AgentError, match="um ai profile ls"):
        agents.resolve("nope", "personal")


# --- Claude Code ------------------------------------------------------------------------------

def test_claude_reads_in_plan_mode_with_no_mcp_and_the_prompt_on_stdin(env, tmp_path):
    prof, agent = agents.resolve("deep", "work")
    fake = FakeRun(json.dumps({"type": "result", "is_error": False, "result": "ok", "total_cost_usd": 0.12,
                               "structured_output": {"enough": True}}))
    r = agent.run(prof, req(tmp_path, schema=SCHEMA), runner=fake)
    argv, kw = fake.calls[0]
    assert argv[:2] == ["claude", "-p"]
    assert argv[argv.index("--permission-mode") + 1] == "plan"
    assert argv[argv.index("--model") + 1] == "opus" and argv[argv.index("--effort") + 1] == "high"
    assert "--strict-mcp-config" in argv and "--no-session-persistence" in argv
    assert argv[argv.index("--output-format") + 1] == "json"
    assert json.loads(argv[argv.index("--json-schema") + 1]) == SCHEMA
    assert kw["input"].startswith("Read the Ticket") and kw["cwd"] == tmp_path
    assert r.data == {"enough": True} and r.text == "ok" and r.cost_usd == 0.12 and r.agent == "claude"


def test_claude_edits_with_accept_edits_even_when_the_profile_says_plan(env, tmp_path):
    prof, agent = agents.resolve("deep", "work")  # deep says plan; Verification must still edit
    fake = FakeRun(json.dumps({"is_error": False, "result": "done"}))
    agent.run(prof, req(tmp_path, access=Access.EDIT), runner=fake)
    argv = fake.calls[0][0]
    assert argv[argv.index("--permission-mode") + 1] == "acceptEdits" and "--json-schema" not in argv


def test_claude_never_bypasses_permissions(env, tmp_path):
    (env.config / "profiles.toml").write_text('[profile.wild]\nagent = "claude"\npermission_mode = "bypassPermissions"\n')
    prof, agent = agents.resolve("wild", "personal")
    fake = FakeRun(json.dumps({"is_error": False, "result": "x"}))
    agent.run(prof, req(tmp_path, access=Access.EDIT), runner=fake)
    assert "bypassPermissions" not in fake.calls[0][0]


def test_claude_reporting_an_error_is_an_agent_error(env, tmp_path):
    prof, agent = agents.resolve("build", "work")
    with pytest.raises(AgentError, match="usage limit"):
        agent.run(prof, req(tmp_path), runner=FakeRun(json.dumps({"is_error": True, "result": "usage limit reached"})))


def test_claude_without_structured_output_when_one_was_asked_is_an_error(env, tmp_path):
    prof, agent = agents.resolve("deep", "work")
    with pytest.raises(AgentError, match="no structured output"):
        agent.run(prof, req(tmp_path, schema=SCHEMA), runner=FakeRun(json.dumps({"is_error": False, "result": "hm"})))


# --- Copilot ----------------------------------------------------------------------------------

def test_copilot_reads_with_writes_denied_and_no_builtin_mcp(env, tmp_path):
    prof, agent = agents.resolve("copilot", "work")
    fake = FakeRun('Here you go:\n```json\n{"enough": false}\n```\n')
    r = agent.run(prof, req(tmp_path, schema=SCHEMA, extra_dirs=[Path("/src/contracts")]), runner=fake)
    argv, _kw = fake.calls[0]
    assert argv[0] == "copilot" and "-s" in argv and "--no-color" in argv and "--disable-builtin-mcps" in argv
    assert "--deny-tool=write" in argv and "--allow-tool=write" not in argv
    assert not any(a in argv for a in ("--yolo", "--allow-all", "--allow-all-tools", "--allow-all-paths"))
    assert argv[argv.index("--add-dir") + 1] == "/src/contracts"
    prompt = argv[argv.index("-p") + 1]
    assert prompt.startswith("Read the Ticket") and '"required": ["enough"]' in prompt  # the schema is asked in words
    assert r.data == {"enough": False}


def test_copilot_edits_with_writes_allowed_but_no_shell(env, tmp_path):
    prof, agent = agents.resolve("copilot", "work")
    fake = FakeRun("Changed two files.")
    agent.run(prof, req(tmp_path, access=Access.EDIT), runner=fake)
    argv = fake.calls[0][0]
    assert "--allow-tool=write" in argv and "--deny-tool=shell" in argv


def test_structured_output_missing_a_required_key_is_an_error(env, tmp_path):
    prof, agent = agents.resolve("copilot", "work")
    with pytest.raises(AgentError, match="enough"):
        agent.run(prof, req(tmp_path, schema=SCHEMA), runner=FakeRun('```json\n{"other": 1}\n```'))


def test_copilot_refuses_a_prompt_too_long_for_one_argument(env, tmp_path):
    prof, agent = agents.resolve("copilot", "work")
    with pytest.raises(AgentError, match="one argument"):
        agent.run(prof, Request(prompt="x" * 130_000, cwd=tmp_path), runner=FakeRun("never"))


# --- Gemini (personal Mode) -------------------------------------------------------------------

def test_gemini_reads_in_plan_approval_mode(env, tmp_path):
    prof, agent = agents.resolve("agy-quick", "personal")
    fake = FakeRun(json.dumps({"response": '{"enough": true}', "stats": {}}))
    r = agent.run(prof, req(tmp_path, schema=SCHEMA), runner=fake)
    argv, kw = fake.calls[0]
    assert argv[0] == "gemini" and argv[argv.index("--approval-mode") + 1] == "plan"
    assert argv[argv.index("-o") + 1] == "json" and "--yolo" not in argv
    assert kw["input"].startswith("Read the Ticket")
    assert r.data == {"enough": True}


def test_gemini_edits_with_auto_edit(env, tmp_path):
    prof, agent = agents.resolve("agy-deep", "personal")
    fake = FakeRun(json.dumps({"response": "done"}))
    agent.run(prof, req(tmp_path, access=Access.EDIT), runner=fake)
    assert fake.calls[0][0][fake.calls[0][0].index("--approval-mode") + 1] == "auto_edit"


# --- failures every Agent shares --------------------------------------------------------------

@pytest.mark.parametrize("fake, word", [
    (FakeRun(returncode=1, stderr="Not logged in. Run /login"), "Not logged in"),
    (FakeRun(raises=FileNotFoundError("claude")), "not installed"),
    (FakeRun(raises=subprocess.TimeoutExpired("claude", 5)), "timed out"),
    (FakeRun("not json at all"), "could not read"),
])
def test_failures_become_agent_errors(env, tmp_path, fake, word):
    prof, agent = agents.resolve("build", "work")
    with pytest.raises(AgentError, match=word):
        agent.run(prof, req(tmp_path, timeout_s=5), runner=fake)


def test_every_agent_records_its_tested_version():
    for a in agents.ADAPTERS.values():
        assert a.tested_version and a.cli
