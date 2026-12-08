// Package runtime is the thin composition root that wires OS detection,
// manifest loading (embedded or filesystem), pure domain planning, file
// deployment, and package providers into an umbra.Engine consumed by
// cmd/umbra and the localized tui/ module.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/config"
	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/platform"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Options configures the runtime Engine.
type Options struct {
	// ManifestDir overrides the embedded manifests when non-empty.
	ManifestDir string
	// SourceDir overrides the embedded config/ assets when non-empty (enables native symlinks).
	SourceDir string
	// HomeDir overrides the detected home directory (for isolated testing/sandboxes).
	HomeDir string
	// StateDir overrides the detected state directory (where state.json and backups live).
	StateDir string
	// Probe overrides host OS inspection for testing. Defaults to platform.LiveProbe{}.
	Probe platform.Probe
	// Runner overrides external command execution for testing. Defaults to providers.ExecRunner{}.
	Runner providers.Runner
}

type engine struct {
	opts      Options
	probe     platform.Probe
	runner    providers.Runner
	bundle    domain.Bundle
	providers map[string]providers.Provider
}

// NewEngine constructs a ready-to-use umbra.Engine backed by either the
// embedded manifests/configs or explicit directory overrides.
func NewEngine(opts Options) (umbra.Engine, error) {
	probe := opts.Probe
	if probe == nil {
		probe = platform.LiveProbe{}
	}
	runner := opts.Runner
	if runner == nil {
		runner = providers.ExecRunner{}
	}

	var fsys fs.FS = manifests.FS
	if strings.TrimSpace(opts.ManifestDir) != "" {
		fsys = os.DirFS(opts.ManifestDir)
	}

	raw, err := loadRawBundle(fsys)
	if err != nil {
		return nil, err
	}
	bundle, err := domain.ParseBundle(raw)
	if err != nil {
		return nil, err
	}
	lock, err := loadMiseLock(fsys)
	if err != nil {
		return nil, err
	}

	return &engine{
		opts:      opts,
		probe:     probe,
		runner:    runner,
		bundle:    bundle,
		providers: providers.Registry(lock),
	}, nil
}

func (e *engine) detectEnv() umbra.Environment {
	env := platform.Detect(e.probe)
	if strings.TrimSpace(e.opts.HomeDir) != "" {
		env.HomeDir = e.opts.HomeDir
	}
	if strings.TrimSpace(e.opts.StateDir) != "" {
		env.StateDir = e.opts.StateDir
	} else if strings.TrimSpace(e.opts.HomeDir) != "" {
		env.StateDir = filepath.Join(e.opts.HomeDir, ".local", "state", "umbra")
	}
	return env
}

func (e *engine) Detect() (umbra.Environment, error) {
	return e.detectEnv(), nil
}

func (e *engine) Plan(sel umbra.Selection) (umbra.Plan, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, false); err != nil {
		return umbra.Plan{}, err
	}
	return domain.BuildPlan(env, sel, e.bundle)
}

func (e *engine) Doctor(sel umbra.Selection) (umbra.DoctorReport, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.DoctorReport{}, err
	}
	return domain.EvaluateDoctor(env, sel, e.bundle), nil
}

func (e *engine) Diff(sel umbra.Selection) (umbra.DiffReport, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.DiffReport{}, err
	}
	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	items, err := e.buildDeployItems(env, plan, false)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	entries, err := deploy.Diff(env.StateDir, items)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	return umbra.DiffReport{
		Environment: env,
		Selection:   plan.Selection,
		Entries:     entries,
	}, nil
}

func (e *engine) Apply(sel umbra.Selection, opts umbra.ApplyOptions, emit umbra.EventHandler) (umbra.ApplyResult, error) {
	env := e.detectEnv()
	stored, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return umbra.ApplyResult{}, err
	}
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.ApplyResult{}, err
	}
	res, err := e.apply(env, sel, opts, emit)
	if err != nil {
		return res, err
	}
	// The first apply of an environment records its Mode (ADR 0055).
	if stored == "" && !opts.DryRun {
		if err := deploy.WriteMode(env.StateDir, sel.Mode); err != nil {
			return res, err
		}
	}
	return res, nil
}

// apply runs a plan with no Mode checks; Apply and ChangeMode check first.
func (e *engine) apply(env umbra.Environment, sel umbra.Selection, opts umbra.ApplyOptions, emit umbra.EventHandler) (umbra.ApplyResult, error) {
	if opts.SkipTools {
		sel.SkipTools = true
	}
	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return umbra.ApplyResult{}, err
	}

	send := func(phase, id, status, msg string) {
		if emit != nil {
			emit(umbra.Event{Phase: phase, ActionID: id, Status: status, Message: msg})
		}
	}

	res := umbra.ApplyResult{
		Plan:   plan,
		DryRun: opts.DryRun,
	}
	ctx := context.Background()

	// 1. Layer B: native OS packages.
	if !opts.SkipPackages {
		for _, act := range plan.Actions {
			if act.Kind != umbra.ActionInstallPackage || act.NoOp {
				continue
			}
			send("packages", act.ID, "start", act.Target)
			if opts.DryRun {
				res.PackagesInstalled++
				send("packages", act.ID, "dry-run", act.Target)
				continue
			}
			prov, ok := e.providers[act.Provider]
			if !ok {
				return res, fmt.Errorf("unknown package provider %q for %s", act.Provider, act.ID)
			}
			if err := prov.Install(ctx, e.runner, env, act.Target); err != nil {
				send("packages", act.ID, "fail", err.Error())
				return res, err
			}
			res.PackagesInstalled++
			send("packages", act.ID, "ok", act.Target)
		}
	}

	// 2. Layer A: universal dev/CLI tools via mise.
	if !opts.SkipTools && !sel.SkipTools {
		miseProv := e.providers["mise"]
		for _, act := range plan.Actions {
			if act.Kind != umbra.ActionInstallTool || act.NoOp {
				continue
			}
			send("tools", act.ID, "start", act.Target)
			if opts.DryRun {
				res.ToolsInstalled++
				send("tools", act.ID, "dry-run", act.Target)
				continue
			}
			if err := miseProv.Install(ctx, e.runner, env, act.Target); err != nil {
				send("tools", act.ID, "fail", err.Error())
				return res, err
			}
			res.ToolsInstalled++
			send("tools", act.ID, "ok", act.Target)
		}
	}

	// 3. Plain shared configs from config/.
	items, err := e.buildDeployItems(env, plan, opts.PreferSymlink)
	if err != nil {
		return res, err
	}
	send("configs", "", "start", fmt.Sprintf("reconciling %d config file(s)", len(items)))
	dres, err := deploy.Apply(env.StateDir, plan.Selection.Theme, items, deploy.Options{
		DryRun: opts.DryRun,
		Force:  opts.Force,
	})
	if err != nil {
		send("configs", "", "fail", err.Error())
		return res, err
	}
	res.ConfigsChanged = dres.Changed
	res.ConfigsUnchanged = dres.Unchanged
	res.ConfigsBackedUp = dres.BackedUp
	send("configs", "", "ok", fmt.Sprintf("%d changed, %d unchanged", dres.Changed, dres.Unchanged))

	// 4. OS hooks (Windows PowerShell marked profile block, Omarchy Lua layer).
	for _, act := range plan.Actions {
		if act.Kind != umbra.ActionConfigureOS || act.NoOp {
			continue
		}
		switch act.ID {
		case "os:powershell-profile":
			dest := e.expandDest(env, act.Target)
			blockBytes, err := e.readConfigAsset("config/powershell/profile.ps1")
			if err != nil {
				return res, err
			}
			if opts.DryRun {
				res.OSHooksChanged++
				send("os", act.ID, "dry-run", dest)
				continue
			}
			changed, err := deploy.UpsertMarkedBlock(dest, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd, string(blockBytes))
			if err != nil {
				return res, err
			}
			if changed {
				res.OSHooksChanged++
			}
			send("os", act.ID, "ok", dest)
		}
	}

	return res, nil
}

func (e *engine) Uninstall(emit umbra.EventHandler) (umbra.UninstallResult, error) {
	env := e.detectEnv()
	res, err := deploy.Uninstall(env.StateDir)
	if err != nil {
		return res, err
	}
	if env.Target == umbra.TargetWindows {
		pwshProfile := e.expandDest(env, `%USERPROFILE%\Documents\PowerShell\Microsoft.PowerShell_profile.ps1`)
		if removed, err := deploy.RemoveMarkedBlock(pwshProfile, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd); err == nil && removed {
			res.CleanedHooks = append(res.CleanedHooks, pwshProfile)
		}
	}
	if emit != nil {
		emit(umbra.Event{
			Phase:   "uninstall",
			Status:  "ok",
			Message: fmt.Sprintf("removed %d file(s), restored %d backup(s)", len(res.Removed), len(res.Restored)),
		})
	}
	return res, nil
}

func (e *engine) buildDeployItems(env umbra.Environment, plan umbra.Plan, preferSymlink bool) ([]deploy.Item, error) {
	cfgByID := make(map[string]domain.ConfigSpec, len(e.bundle.Configs.Configs))
	for _, c := range e.bundle.Configs.Configs {
		cfgByID["cfg:"+c.ID] = c
	}

	themeKey := string(plan.Selection.Theme)
	themeName := "umbra"
	if themeKey != "" && themeKey != "umbra" {
		themeName = "umbra-" + themeKey
	}

	var items []deploy.Item
	for _, act := range plan.Actions {
		if act.Kind != umbra.ActionLinkConfig || act.NoOp {
			continue
		}
		spec, ok := cfgByID[act.ID]
		if !ok {
			continue
		}
		raw, err := e.readConfigAsset(spec.Source)
		if err != nil {
			return nil, fmt.Errorf("load config %s: %w", spec.Source, err)
		}
		rendered := renderConfigPlaceholders(string(raw), themeKey, themeName)
		hasPlaceholders := rendered != string(raw)

		var srcDisk string
		if strings.TrimSpace(e.opts.SourceDir) != "" && !hasPlaceholders {
			candidate := filepath.Join(e.opts.SourceDir, filepath.FromSlash(spec.Source))
			if abs, err := filepath.Abs(candidate); err == nil {
				if _, err := os.Stat(abs); err == nil {
					srcDisk = abs
				}
			}
		}

		items = append(items, deploy.Item{
			ID:            act.ID,
			Component:     act.Component,
			SourceLabel:   spec.Source,
			SourcePath:    srcDisk,
			Content:       []byte(rendered),
			DestPath:      e.expandDest(env, act.Target),
			PreferSymlink: preferSymlink && srcDisk != "",
		})
	}

	// Omarchy additive Lua override file (managed via the same ledger so uninstall removes it cleanly).
	for _, act := range plan.Actions {
		if act.ID == "os:omarchy-lua-layer" && act.Kind == umbra.ActionConfigureOS && !act.NoOp {
			raw, err := e.readConfigAsset("config/omarchy/umbra.lua")
			if err != nil {
				return nil, err
			}
			rendered := renderConfigPlaceholders(string(raw), themeKey, themeName)
			items = append(items, deploy.Item{
				ID:          act.ID,
				Component:   act.Component,
				SourceLabel: "config/omarchy/umbra.lua",
				Content:     []byte(rendered),
				DestPath:    e.expandDest(env, act.Target),
			})
		}
	}

	return items, nil
}

func (e *engine) readConfigAsset(source string) ([]byte, error) {
	if strings.TrimSpace(e.opts.SourceDir) != "" {
		diskPath := filepath.Join(e.opts.SourceDir, filepath.FromSlash(source))
		if data, err := os.ReadFile(diskPath); err == nil {
			return data, nil
		}
	}
	trimmed := strings.TrimPrefix(source, "config/")
	return fs.ReadFile(config.FS, trimmed)
}

func (e *engine) expandDest(env umbra.Environment, pattern string) string {
	var appData, localAppData, xdgConfig string
	if strings.TrimSpace(e.opts.HomeDir) == "" {
		appData = e.probe.Getenv("APPDATA")
		localAppData = e.probe.Getenv("LOCALAPPDATA")
		xdgConfig = e.probe.Getenv("XDG_CONFIG_HOME")
	}
	return deploy.ExpandPath(pattern, env.HomeDir, appData, localAppData, xdgConfig)
}

func renderConfigPlaceholders(src, themeKey, themeName string) string {
	r := strings.NewReplacer(
		"{{THEME_KEY}}", themeKey,
		"{{THEME_NAME}}", themeName,
	)
	return r.Replace(src)
}

// loadMiseLock reads mise.lock beside the manifests (ADR 0060). A manifest directory without
// one installs every tool as before, resolving versions online.
func loadMiseLock(fsys fs.FS) (*providers.MiseLock, error) {
	b, err := fs.ReadFile(fsys, "mise.lock")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mise.lock: %w", err)
	}
	return providers.ParseMiseLock(b)
}

func loadRawBundle(fsys fs.FS) (domain.RawBundle, error) {
	raw := domain.RawBundle{
		Modes:       make(map[string][]byte),
		OSManifests: make(map[string][]byte),
	}

	profileEntries, err := fs.ReadDir(fsys, "modes")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read profiles manifests: %w", err)
	}
	for _, entry := range profileEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, "modes/"+entry.Name())
		if err != nil {
			return domain.RawBundle{}, fmt.Errorf("read profile %s: %w", entry.Name(), err)
		}
		key := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		raw.Modes[key] = data
	}

	osEntries, err := fs.ReadDir(fsys, "os")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read os manifests: %w", err)
	}
	for _, entry := range osEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, "os/"+entry.Name())
		if err != nil {
			return domain.RawBundle{}, fmt.Errorf("read os manifest %s: %w", entry.Name(), err)
		}
		key := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		raw.OSManifests[key] = data
	}

	toolsData, err := fs.ReadFile(fsys, "tools.json")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read tools.json: %w", err)
	}
	raw.ToolsJSON = toolsData

	configsData, err := fs.ReadFile(fsys, "configs.json")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read configs.json: %w", err)
	}
	raw.ConfigsJSON = configsData

	return raw, nil
}
