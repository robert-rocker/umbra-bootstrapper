package domain

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// BuildPlan computes a deterministic, idempotent Plan from Environment, Selection, and Bundle.
func BuildPlan(env umbra.Environment, sel umbra.Selection, bundle Bundle) (umbra.Plan, error) {
	if !env.Supported() {
		return umbra.Plan{}, fmt.Errorf("unsupported environment: os=%q target=%q", env.OS, env.Target)
	}

	profileName, err := umbra.ParseMode(string(sel.Mode))
	if err != nil {
		return umbra.Plan{}, err
	}
	sel.Mode = profileName

	themeName, err := umbra.ParseThemeVariant(string(sel.Theme))
	if err != nil {
		return umbra.Plan{}, err
	}
	sel.Theme = themeName

	profile, ok := bundle.Modes[profileName]
	if !ok {
		return umbra.Plan{}, fmt.Errorf("profile manifest %q not found", profileName)
	}

	selectedSet, skipSet := resolveComponentSets(profile, sel)
	plan := umbra.Plan{
		Environment: env,
		Selection:   sel,
		Actions:     []umbra.Action{},
	}

	if env.PackageManager == "" {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf("no native package manager detected for %s (%s)", env.Target, env.OS))
	}

	// 1. Layer B: thin OS-native packages.
	if osManifest, ok := bundle.OSManifests[env.OS]; ok {
		pkgs := make([]PackageSpec, len(osManifest.Packages))
		copy(pkgs, osManifest.Packages)
		sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].ID < pkgs[j].ID })

		for _, pkg := range pkgs {
			if !matchesTarget(pkg.Targets, env.Target) {
				continue
			}
			if !selectedSet[pkg.Component] {
				continue
			}
			if skipSet[pkg.Component] {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "pkg:" + pkg.ID,
					Kind:      umbra.ActionSkip,
					Component: pkg.Component,
					Provider:  providerOrNone(env.PackageManager),
					Target:    pkg.ID,
					Summary:   pkg.Description,
					Reason:    "excluded by --skip",
					NoOp:      true,
				})
				continue
			}
			if dec := EvaluatePackage(profile, pkg); !dec.Allowed {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "pkg:" + pkg.ID,
					Kind:      umbra.ActionSkip,
					Component: pkg.Component,
					Provider:  providerOrNone(env.PackageManager),
					Target:    pkg.ID,
					Summary:   pkg.Description,
					Reason:    dec.Reason,
					NoOp:      true,
				})
				continue
			}

			pkgName := pkg.Packages[env.PackageManager]
			if pkgName == "" {
				continue
			}

			installed := pkg.Command != "" && hasAnyTool(env.Tools, pkg.Command)
			act := umbra.Action{
				ID:        fmt.Sprintf("pkg:%s:%s", env.PackageManager, pkg.ID),
				Kind:      umbra.ActionInstallPackage,
				Component: pkg.Component,
				Provider:  env.PackageManager,
				Target:    pkgName,
				Summary:   pkg.Description,
				NoOp:      installed,
			}
			if installed {
				act.Reason = "already installed"
			}
			plan.Actions = append(plan.Actions, act)
		}
	}

	// 2. Layer A: universal dev/CLI toolchain via mise.
	if sel.SkipTools {
		plan.Actions = append(plan.Actions, umbra.Action{
			ID:        "tool:mise:all",
			Kind:      umbra.ActionSkip,
			Component: "tools",
			Provider:  "mise",
			Target:    "manifests/mise.toml",
			Summary:   "Universal CLI and runtime toolchain via mise",
			Reason:    "skipped via --skip-tools",
			NoOp:      true,
		})
	} else {
		plan.Actions = append(plan.Actions, umbra.Action{
			ID:        "tool:mise:bootstrap",
			Kind:      umbra.ActionInstallTool,
			Component: "tools",
			Provider:  "mise",
			Target:    "mise",
			Summary:   "Ensure mise universal tool manager is installed",
			NoOp:      env.HasMise,
			Reason:    reasonIf(env.HasMise, "already installed"),
		})

		tools := make([]ToolSpec, len(bundle.Tools.Tools))
		copy(tools, bundle.Tools.Tools)
		sort.Slice(tools, func(i, j int) bool { return tools[i].ID < tools[j].ID })

		for _, tool := range tools {
			if !matchesTarget(tool.Targets, env.Target) {
				continue
			}
			if !selectedSet[tool.Component] {
				continue
			}
			if skipSet[tool.Component] {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "tool:mise:" + tool.ID,
					Kind:      umbra.ActionSkip,
					Component: tool.Component,
					Provider:  "mise",
					Target:    tool.MisePkg,
					Summary:   tool.Description,
					Reason:    "excluded by --skip",
					NoOp:      true,
				})
				continue
			}
			if dec := EvaluateTool(profile, tool); !dec.Allowed {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "tool:mise:" + tool.ID,
					Kind:      umbra.ActionSkip,
					Component: tool.Component,
					Provider:  "mise",
					Target:    tool.MisePkg,
					Summary:   tool.Description,
					Reason:    dec.Reason,
					NoOp:      true,
				})
				continue
			}

			installed := hasAnyTool(env.Tools, append([]string{tool.Command}, tool.AltCommands...)...)
			plan.Actions = append(plan.Actions, umbra.Action{
				ID:        "tool:mise:" + tool.ID,
				Kind:      umbra.ActionInstallTool,
				Component: tool.Component,
				Provider:  "mise",
				Target:    tool.MisePkg,
				Summary:   tool.Description,
				NoOp:      installed,
				Reason:    reasonIf(installed, "already installed"),
			})
		}
	}

	// 3. Plain shared configs from config/.
	configs := make([]ConfigSpec, len(bundle.Configs.Configs))
	copy(configs, bundle.Configs.Configs)
	sort.Slice(configs, func(i, j int) bool { return configs[i].ID < configs[j].ID })

	for _, cfg := range configs {
		if !matchesTarget(cfg.Targets, env.Target) {
			continue
		}
		if !selectedSet[cfg.Component] {
			continue
		}
		dest := resolveDestination(cfg.Destinations, env)
		if dest == "" {
			continue
		}
		if skipSet[cfg.Component] {
			plan.Actions = append(plan.Actions, umbra.Action{
				ID:        "cfg:" + cfg.ID,
				Kind:      umbra.ActionSkip,
				Component: cfg.Component,
				Provider:  "deploy",
				Target:    dest,
				Summary:   cfg.Description,
				Reason:    "excluded by --skip",
				NoOp:      true,
			})
			continue
		}
		if dec := EvaluateConfig(profile, cfg); !dec.Allowed {
			plan.Actions = append(plan.Actions, umbra.Action{
				ID:        "cfg:" + cfg.ID,
				Kind:      umbra.ActionSkip,
				Component: cfg.Component,
				Provider:  "deploy",
				Target:    dest,
				Summary:   cfg.Description,
				Reason:    dec.Reason,
				NoOp:      true,
			})
			continue
		}

		plan.Actions = append(plan.Actions, umbra.Action{
			ID:        "cfg:" + cfg.ID,
			Kind:      umbra.ActionLinkConfig,
			Component: cfg.Component,
			Provider:  "deploy",
			Target:    dest,
			Summary:   fmt.Sprintf("%s (theme: %s)", cfg.Description, themeName),
		})
	}

	// 4. OS-specific hooks (WSL, Omarchy, Windows).
	if osManifest, ok := bundle.OSManifests[env.OS]; ok {
		hooks := make([]OSHookSpec, len(osManifest.OSHooks))
		copy(hooks, osManifest.OSHooks)
		sort.Slice(hooks, func(i, j int) bool { return hooks[i].ID < hooks[j].ID })

		for _, hook := range hooks {
			if !matchesTarget(hook.Targets, env.Target) {
				continue
			}
			if !selectedSet[hook.Component] {
				continue
			}
			if skipSet[hook.Component] {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "os:" + hook.ID,
					Kind:      umbra.ActionSkip,
					Component: hook.Component,
					Provider:  "os",
					Target:    hook.TargetPath,
					Summary:   hook.Description,
					Reason:    "excluded by --skip",
					NoOp:      true,
				})
				continue
			}
			if dec := EvaluateOSHook(profile, hook); !dec.Allowed {
				plan.Actions = append(plan.Actions, umbra.Action{
					ID:        "os:" + hook.ID,
					Kind:      umbra.ActionSkip,
					Component: hook.Component,
					Provider:  "os",
					Target:    hook.TargetPath,
					Summary:   hook.Description,
					Reason:    dec.Reason,
					NoOp:      true,
				})
				continue
			}
			plan.Actions = append(plan.Actions, umbra.Action{
				ID:        "os:" + hook.ID,
				Kind:      umbra.ActionConfigureOS,
				Component: hook.Component,
				Provider:  "os",
				Target:    hook.TargetPath,
				Summary:   hook.Description,
			})
		}
	}

	return plan, nil
}

func resolveComponentSets(profile ModeManifest, sel umbra.Selection) (selected map[string]bool, skipped map[string]bool) {
	selected = make(map[string]bool)
	skipped = make(map[string]bool)

	base := profile.DefaultComponents
	if len(sel.Components) > 0 {
		base = sel.Components
	}
	for _, c := range base {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			selected[trimmed] = true
		}
	}
	for _, c := range sel.Skip {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			skipped[trimmed] = true
		}
	}
	return selected, skipped
}

func matchesTarget(targets []string, target umbra.Target) bool {
	if len(targets) == 0 {
		return true
	}
	return slices.Contains(targets, string(target)) || slices.Contains(targets, "all")
}

func resolveDestination(dests map[string]string, env umbra.Environment) string {
	if d := dests[string(env.Target)]; d != "" {
		return d
	}
	if d := dests[string(env.OS)]; d != "" {
		return d
	}
	return dests["default"]
}

func hasAnyTool(tools map[string]bool, cmds ...string) bool {
	for _, c := range cmds {
		if c != "" && tools[c] {
			return true
		}
	}
	return false
}

func providerOrNone(pm string) string {
	if pm == "" {
		return "none"
	}
	return pm
}

func reasonIf(cond bool, msg string) string {
	if cond {
		return msg
	}
	return ""
}
