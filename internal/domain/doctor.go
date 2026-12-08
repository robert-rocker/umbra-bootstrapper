package domain

import (
	"fmt"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// EvaluateDoctor inspects an Environment against a Selection and Bundle,
// returning a structured diagnostic report without performing any side effects.
func EvaluateDoctor(env umbra.Environment, sel umbra.Selection, bundle Bundle) umbra.DoctorReport {
	profileName, err := umbra.ParseMode(string(sel.Mode))
	if err != nil {
		profileName = umbra.ModePersonal
	}

	report := umbra.DoctorReport{
		Environment: env,
		Mode:        profileName,
		Checks:      []umbra.CheckResult{},
	}

	// 1. Platform support check.
	if env.Supported() {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "platform",
			Category: "environment",
			Status:   umbra.CheckPass,
			Message:  fmt.Sprintf("%s (%s/%s)", env.Target, env.OS, env.Arch),
		})
	} else {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "platform",
			Category: "environment",
			Status:   umbra.CheckFail,
			Message:  fmt.Sprintf("unsupported platform: os=%s target=%s", env.OS, env.Target),
			Hint:     "supported targets: linux-native, wsl, omarchy, macos, windows",
		})
	}

	// 2. Native package manager check.
	if env.PackageManager != "" {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "package-manager",
			Category: "environment",
			Status:   umbra.CheckPass,
			Message:  fmt.Sprintf("native package manager available: %s", env.PackageManager),
		})
	} else {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "package-manager",
			Category: "environment",
			Status:   umbra.CheckWarn,
			Message:  "no native package manager detected on PATH",
			Hint:     "install apt/pacman/dnf (Linux), Homebrew (macOS), or winget (Windows)",
		})
	}

	// 3. Git check (core prerequisite across all OSes).
	if env.Tools["git"] {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "git",
			Category: "core",
			Status:   umbra.CheckPass,
			Message:  "git is available",
		})
	} else {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "git",
			Category: "core",
			Status:   umbra.CheckFail,
			Message:  "git is not installed",
			Hint:     "install git using your native OS package manager",
		})
	}

	// 4. Universal toolchain (mise) check.
	if sel.SkipTools {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "mise",
			Category: "toolchain",
			Status:   umbra.CheckPass,
			Message:  "skipped via --skip-tools",
		})
	} else if env.HasMise {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "mise",
			Category: "toolchain",
			Status:   umbra.CheckPass,
			Message:  "mise universal tool manager is available",
		})
	} else {
		report.Checks = append(report.Checks, umbra.CheckResult{
			Name:     "mise",
			Category: "toolchain",
			Status:   umbra.CheckWarn,
			Message:  "mise is not installed yet",
			Hint:     "run `umbra apply` or install mise from https://mise.jdx.dev",
		})
	}

	// 5. The AI-Standard, the Orchestrator and the Agents (ADR 0052 §5: one doctor).
	report.Checks = append(report.Checks, aiChecks(env, profileName)...)

	// 6. Work-mode policy compliance check: flag blocked personal-only tools on PATH.
	if profile, ok := bundle.Modes[profileName]; ok && profileName == umbra.ModeWork {
		tools := make([]ToolSpec, len(bundle.Tools.Tools))
		copy(tools, bundle.Tools.Tools)
		sort.Slice(tools, func(i, j int) bool { return tools[i].ID < tools[j].ID })

		violations := 0
		for _, tool := range tools {
			if !EvaluateTool(profile, tool).Allowed && hasAnyTool(env.Tools, append([]string{tool.Command}, tool.AltCommands...)...) {
				violations++
				report.Checks = append(report.Checks, umbra.CheckResult{
					Name:     "policy:" + tool.ID,
					Category: "policy",
					Status:   umbra.CheckFail,
					Message:  fmt.Sprintf("personal-only tool %q is installed on a work profile", tool.ID),
					Hint:     "remove personal-only tools in work mode (ADR 0007 / ADR 0050)",
				})
			}
		}
		if violations == 0 {
			report.Checks = append(report.Checks, umbra.CheckResult{
				Name:     "policy:work-boundary",
				Category: "policy",
				Status:   umbra.CheckPass,
				Message:  "no personal-only tools detected in work mode",
			})
		}
	}

	return report
}

// agentCommands are the Agent CLIs the Orchestrator and `umbra ai` can run (ADR 0053), in the
// order the doctor lists them. Work Mode runs only the company's Claude Code and Copilot.
var agentCommands = map[umbra.Mode][]string{
	umbra.ModePersonal: {"claude", "copilot", "gemini", "agy", "ollama"},
	umbra.ModeWork:     {"claude", "copilot"},
}

// aiChecks reports what `umbra ai` and the Orchestrator need. They warn rather than fail: the
// environment engine works without them.
func aiChecks(env umbra.Environment, mode umbra.Mode) []umbra.CheckResult {
	var out []umbra.CheckResult
	if hasAnyTool(env.Tools, "python3", "python") {
		out = append(out, umbra.CheckResult{
			Name: "python", Category: "ai", Status: umbra.CheckPass,
			Message: "python is available (umbra ai)",
		})
	} else {
		out = append(out, umbra.CheckResult{
			Name: "python", Category: "ai", Status: umbra.CheckWarn,
			Message: "python 3 is not installed: `umbra ai` cannot run",
			Hint:    "install python3 with your native package manager",
		})
	}
	if env.Tools["uv"] {
		out = append(out, umbra.CheckResult{
			Name: "uv", Category: "ai", Status: umbra.CheckPass,
			Message: "uv is available (the Orchestrator)",
		})
	} else {
		out = append(out, umbra.CheckResult{
			Name: "uv", Category: "ai", Status: umbra.CheckWarn,
			Message: "uv is not installed: the Orchestrator cannot run",
			Hint:    "run `umbra apply`, which installs uv with mise",
		})
	}
	var found []string
	for _, c := range agentCommands[mode] {
		if env.Tools[c] {
			found = append(found, c)
		}
	}
	if len(found) > 0 {
		out = append(out, umbra.CheckResult{
			Name: "agents", Category: "ai", Status: umbra.CheckPass,
			Message: "Agent CLIs: " + strings.Join(found, ", "),
		})
	} else {
		out = append(out, umbra.CheckResult{
			Name: "agents", Category: "ai", Status: umbra.CheckWarn,
			Message: fmt.Sprintf("no Agent CLI on PATH (%s Mode runs %s)", mode, strings.Join(agentCommands[mode], ", ")),
			Hint:    "install one; the Orchestrator and `umbra ai` run Agents as headless CLIs (ADR 0053)",
		})
	}
	return out
}
