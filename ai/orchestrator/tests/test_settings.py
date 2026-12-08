
import pytest

from umbra_orchestrator import settings

# --- the Mode (ADR 0055) ----------------------------------------------------------------------

def test_no_mode_is_refused_and_says_how_to_set_one(env):
    with pytest.raises(settings.SettingsError, match="umbra mode set personal\\|work"):
        settings.read_mode()


def test_the_recorded_mode_is_read(env):
    env.mode("work")
    assert settings.read_mode() == "work"


def test_um_mode_does_not_override(env, monkeypatch):
    env.mode("personal")
    monkeypatch.setenv("UM_MODE", "work")
    assert settings.read_mode() == "personal"


def test_a_garbled_mode_file_is_refused(env):
    env.mode("home")
    with pytest.raises(settings.SettingsError, match="not personal or work"):
        settings.read_mode()


# --- orchestrator.toml ------------------------------------------------------------------------

def test_the_example_loads_with_its_defaults(env):
    env.config_file()
    cfg = settings.load_config()
    assert cfg.jira.project == "PROJ" and cfg.jira.label == "agent-ok" and cfg.jira.poll_minutes == 5
    assert cfg.jira.transport == "rest"
    assert (cfg.profiles.identification, cfg.profiles.planning, cfg.profiles.verification) == ("deep", "deep", "build")
    (p,) = cfg.projects
    assert p.name == "checkout" and p.aliases == ["checkout-mfe"] and p.verify is None
    assert p.path == env.root / "work" / "checkout"  # ~ expanded


def test_defaults_fill_what_is_left_out(env):
    env.config_file('[jira]\nproject = "PROJ"\nurl = "https://jira.example.com"\n\n[[projects]]\nname = "a"\npath = "/src/a"\n')
    cfg = settings.load_config()
    assert cfg.jira.project == "PROJ" and cfg.jira.label == "agent-ok" and cfg.profiles.verification == "build"
    assert cfg.projects[0].aliases == [] and cfg.projects[0].keywords == []


def test_a_missing_config_names_the_file_and_the_example(env):
    with pytest.raises(settings.SettingsError) as e:
        settings.load_config()
    assert "orchestrator.toml" in str(e.value) and "orchestrator.example.toml" in str(e.value)


@pytest.mark.parametrize("text, word", [
    ('[jira]\nproject = "PROJ"\nurl = "https://j"\npoll_minuts = 5\n', "poll_minuts"),           # a typo is not ignored
    ('[jira]\nproject = "PROJ"\nurl = "https://j"\npoll_minutes = 0\n', "poll_minutes"),
    ('[jira]\nproject = "PROJ"\nurl = "https://j"\ntransport = "soap"\n', "transport"),
    ('[jira]\nproject = "PROJ"\nurl = "ftp://j"\n', "url"),
    ('[jira]\nurl = "https://j"\n', "project"),  # no default key: the company's stays out of the code
    ('[jira]\nproject = "PROJ"\nurl = "https://j"\n[[projects]]\nname = "a"\npath = "/a"\n[[projects]]\nname = "a"\npath = "/b"\n', "twice"),
    ('[jira\n', "TOML"),
])
def test_bad_settings_are_refused_with_the_field(env, text, word):
    env.config_file(text)
    with pytest.raises(settings.SettingsError, match=word):
        settings.load_config()


# --- secrets.env ------------------------------------------------------------------------------

def test_secrets_are_read_and_never_shown(env):
    env.secrets('# the operator\'s own token\nexport JIRA_TOKEN="s3cret-token"\nJIRA_EMAIL=me@example.com\n')
    s = settings.load_secrets()
    assert s.jira_token.get_secret_value() == "s3cret-token" and s.jira_email == "me@example.com"
    assert "s3cret-token" not in repr(s) and "s3cret-token" not in str(s)


def test_secrets_readable_by_others_are_refused(env):
    env.secrets("JIRA_TOKEN=t\n", perm=0o644)
    with pytest.raises(settings.SettingsError, match="chmod 600"):
        settings.load_secrets()


def test_secrets_without_a_token_are_refused(env):
    env.secrets("JIRA_EMAIL=me@example.com\n")
    with pytest.raises(settings.SettingsError, match="JIRA_TOKEN"):
        settings.load_secrets()


def test_missing_secrets_name_the_file(env):
    with pytest.raises(settings.SettingsError, match="secrets.env"):
        settings.load_secrets()


# --- paths ------------------------------------------------------------------------------------

def test_the_database_lives_in_umbras_state_dir(env):
    assert settings.db_path() == env.state / "orchestrator.sqlite3"
