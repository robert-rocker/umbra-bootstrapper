package domain

import (
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func testBundle() Bundle {
	return Bundle{
		Modes: map[umbra.Mode]ModeManifest{
			umbra.ModePersonal: {
				Name:                  umbra.ModePersonal,
				DefaultComponents:     []string{"base", "shell", "prompt", "editor", "tools", "ai"},
				AllowPersonalAccounts: true,
				AllowExternalMCP:      true,
			},
			umbra.ModeWork: {
				Name:                  umbra.ModeWork,
				DefaultComponents:     []string{"base", "shell", "prompt", "editor", "tools", "ai"},
				BlockedTools:          []string{"opencode"},
				AllowPersonalAccounts: false,
				AllowExternalMCP:      false,
			},
		},
		OSManifests: map[umbra.OS]OSManifest{
			umbra.OSLinux: {
				OS: umbra.OSLinux,
				Packages: []PackageSpec{
					{
						ID: "git", Component: "base", Command: "git",
						Packages: map[string]string{"apt": "git", "pacman": "git", "dnf": "git"},
						Required: true, WorkSafe: true, Description: "Git version control",
					},
					{
						ID: "zsh", Component: "shell", Command: "zsh",
						Packages: map[string]string{"apt": "zsh", "pacman": "zsh", "dnf": "zsh"},
						WorkSafe: true, Description: "Z shell",
					},
				},
				OSHooks: []OSHookSpec{
					{
						ID: "wsl-conf", Component: "base", Targets: []string{"wsl"},
						TargetPath: "/etc/wsl.conf", WorkSafe: true, Description: "WSL systemd config",
					},
					{
						ID: "omarchy-lua", Component: "base", Targets: []string{"omarchy"},
						TargetPath: "~/.config/hypr/umbra.lua", WorkSafe: true, Description: "Omarchy additive Lua layer",
					},
				},
			},
			umbra.OSDarwin: {
				OS: umbra.OSDarwin,
				Packages: []PackageSpec{
					{
						ID: "ghostty", Component: "shell", Command: "ghostty",
						Packages: map[string]string{"brew": "ghostty"},
						WorkSafe: true, Description: "Ghostty terminal",
					},
				},
			},
			umbra.OSWindows: {
				OS: umbra.OSWindows,
				Packages: []PackageSpec{
					{
						ID: "pwsh", Component: "shell", Command: "pwsh",
						Packages: map[string]string{"winget": "Microsoft.PowerShell"},
						WorkSafe: true, Description: "PowerShell 7",
					},
				},
				OSHooks: []OSHookSpec{
					{
						ID: "wt-fragment", Component: "shell", Targets: []string{"windows"},
						TargetPath: "%LOCALAPPDATA%\\Microsoft\\Windows Terminal\\Fragments\\Umbra\\umbra.json",
						WorkSafe:   true, Description: "Windows Terminal theme fragment",
					},
				},
			},
		},
		Tools: ToolCatalog{
			Tools: []ToolSpec{
				{ID: "starship", MisePkg: "starship", Component: "prompt", Command: "starship", WorkSafe: true, Description: "Starship prompt"},
				{ID: "ripgrep", MisePkg: "ripgrep", Component: "tools", Command: "rg", WorkSafe: true, Description: "ripgrep"},
				{ID: "opencode", MisePkg: "npm:opencode-ai", Component: "ai", Command: "opencode", WorkSafe: false, Description: "Personal AI CLI"},
			},
		},
		Configs: ConfigCatalog{
			Configs: []ConfigSpec{
				{
					ID: "starship", Component: "prompt", Source: "config/starship.toml",
					Destinations: map[string]string{
						"default": "~/.config/starship.toml",
						"windows": "%USERPROFILE%\\.config\\starship.toml",
					},
					WorkSafe: true, Description: "Starship prompt configuration",
				},
			},
		},
	}
}

func TestWorkProfileBlocksNonWorkSafeToolsAcrossAllOSes(t *testing.T) {
	b := testBundle()
	envs := []umbra.Environment{
		{OS: umbra.OSLinux, Arch: "amd64", Target: umbra.TargetLinuxNative, PackageManager: "apt", Tools: map[string]bool{}},
		{OS: umbra.OSLinux, Arch: "amd64", Target: umbra.TargetWSL, PackageManager: "pacman", IsWSL: true, Tools: map[string]bool{}},
		{OS: umbra.OSLinux, Arch: "amd64", Target: umbra.TargetOmarchy, PackageManager: "pacman", IsOmarchy: true, Tools: map[string]bool{}},
		{OS: umbra.OSDarwin, Arch: "arm64", Target: umbra.TargetMacOS, PackageManager: "brew", Tools: map[string]bool{}},
		{OS: umbra.OSWindows, Arch: "amd64", Target: umbra.TargetWindows, PackageManager: "winget", Tools: map[string]bool{}},
	}

	for _, env := range envs {
		t.Run(string(env.Target), func(t *testing.T) {
			plan, err := BuildPlan(env, umbra.Selection{Mode: umbra.ModeWork, Theme: umbra.ThemeUmbra}, b)
			if err != nil {
				t.Fatalf("BuildPlan failed: %v", err)
			}
			foundSkip := false
			for _, act := range plan.Actions {
				if act.ID == "tool:mise:opencode" {
					if act.Kind != umbra.ActionSkip || !act.NoOp {
						t.Fatalf("opencode must be ActionSkip+NoOp in work mode, got %+v", act)
					}
					foundSkip = true
				}
			}
			if !foundSkip {
				t.Fatalf("expected explicit skip action for opencode in work mode")
			}
		})
	}
}

func TestBuildPlanIdempotencyAndExitPaths(t *testing.T) {
	b := testBundle()
	env := umbra.Environment{
		OS:             umbra.OSWindows,
		Arch:           "amd64",
		Target:         umbra.TargetWindows,
		PackageManager: "winget",
		HasMise:        true,
		Tools: map[string]bool{
			"pwsh":     true,
			"starship": true,
			"rg":       true,
			"opencode": true,
		},
	}

	plan, err := BuildPlan(env, umbra.Selection{
		Mode:      umbra.ModePersonal,
		Theme:     umbra.ThemeLux,
		Skip:      []string{"prompt"},
		SkipTools: true,
	}, b)
	if err != nil {
		t.Fatalf("BuildPlan failed: %v", err)
	}

	var sawPwshNoOp, sawSkipTools, sawSkipStarshipCfg bool
	for _, a := range plan.Actions {
		switch a.ID {
		case "pkg:winget:pwsh":
			if !a.NoOp || a.Reason != "already installed" {
				t.Errorf("expected pwsh to be NoOp already installed, got %+v", a)
			}
			sawPwshNoOp = true
		case "tool:mise:all":
			if a.Kind != umbra.ActionSkip {
				t.Errorf("expected SkipTools action, got %+v", a)
			}
			sawSkipTools = true
		case "cfg:starship":
			if a.Kind != umbra.ActionSkip || a.Target != "%USERPROFILE%\\.config\\starship.toml" {
				t.Errorf("expected windows starship config skip, got %+v", a)
			}
			sawSkipStarshipCfg = true
		}
	}
	if !sawPwshNoOp || !sawSkipTools || !sawSkipStarshipCfg {
		t.Fatalf("missing expected actions: pwsh=%v skipTools=%v skipCfg=%v", sawPwshNoOp, sawSkipTools, sawSkipStarshipCfg)
	}
}

func TestEvaluateDoctorPolicyViolationInWorkMode(t *testing.T) {
	b := testBundle()
	env := umbra.Environment{
		OS:             umbra.OSLinux,
		Arch:           "amd64",
		Target:         umbra.TargetWSL,
		PackageManager: "apt",
		HasMise:        true,
		Tools:          map[string]bool{"git": true, "opencode": true},
	}

	rep := EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModeWork}, b)
	if rep.OK() {
		t.Fatalf("expected work doctor to fail when personal-only tool opencode is installed")
	}

	delete(env.Tools, "opencode")
	repClean := EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModeWork}, b)
	if !repClean.OK() {
		t.Fatalf("expected clean work doctor to pass, got %+v", repClean.Checks)
	}
}

func TestEvaluateDoctorAIChecks(t *testing.T) {
	b := testBundle()
	env := umbra.Environment{
		OS: umbra.OSLinux, Arch: "amd64", Target: umbra.TargetWSL, PackageManager: "apt", HasMise: true,
		Tools: map[string]bool{"git": true, "python3": true, "uv": true, "claude": true, "gemini": true},
	}
	byName := func(r umbra.DoctorReport) map[string]umbra.CheckResult {
		m := map[string]umbra.CheckResult{}
		for _, c := range r.Checks {
			m[c.Name] = c
		}
		return m
	}

	got := byName(EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModePersonal}, b))
	for _, n := range []string{"python", "uv", "agents"} {
		if got[n].Status != umbra.CheckPass || got[n].Category != "ai" {
			t.Fatalf("%s: want an ai pass, got %+v", n, got[n])
		}
	}
	if got["agents"].Message != "Agent CLIs: claude, gemini" {
		t.Fatalf("personal agents: %q", got["agents"].Message)
	}

	// Work Mode lists only the company's Agents.
	got = byName(EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModeWork}, b))
	if got["agents"].Message != "Agent CLIs: claude" {
		t.Fatalf("work agents: %q", got["agents"].Message)
	}

	// Missing AI tools warn and never fail the doctor: the engine works without them.
	env.Tools = map[string]bool{"git": true, "gemini": true}
	rep := EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModeWork}, b)
	got = byName(rep)
	for _, n := range []string{"python", "uv", "agents"} {
		if got[n].Status != umbra.CheckWarn || got[n].Hint == "" {
			t.Fatalf("%s: want a warning with a hint, got %+v", n, got[n])
		}
	}
	if !rep.OK() {
		t.Fatalf("AI warnings must not fail the doctor: %+v", rep.Checks)
	}
	env.Tools["python"] = true // Windows names it python
	if byName(EvaluateDoctor(env, umbra.Selection{Mode: umbra.ModeWork}, b))["python"].Status != umbra.CheckPass {
		t.Fatal("python (without the 3) should count")
	}
}
