package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// resolveMode applies ADR 0055 to a Selection: an empty Mode takes the stored one (ErrNoMode
// when there is none); with strict, a Mode other than the stored one is refused.
func resolveMode(env umbra.Environment, sel *umbra.Selection, strict bool) error {
	stored, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return err
	}
	if sel.Mode == "" {
		if stored == "" {
			return umbra.ErrNoMode
		}
		sel.Mode = stored
		return nil
	}
	if _, err := umbra.ParseMode(string(sel.Mode)); err != nil {
		return err
	}
	if strict && stored != "" && stored != sel.Mode {
		return umbra.ModeMismatchError{Stored: stored, Asked: sel.Mode}
	}
	return nil
}

// legacyUmModePath is where `um mode` kept the Mode before ADR 0055: $XDG_STATE_HOME/um/mode,
// a sibling of Umbra's own state directory.
func legacyUmModePath(env umbra.Environment) string {
	return filepath.Join(filepath.Dir(env.StateDir), "um", "mode")
}

func (e *engine) Mode() (umbra.ModeStatus, error) {
	env := e.detectEnv()
	var st umbra.ModeStatus
	m, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return st, err
	}
	st.Mode = m
	if led, err := deploy.LoadState(env.StateDir); err == nil && led.LegacyMode != "" {
		st.Legacy = append(st.Legacy, umbra.LegacyMode{Source: deploy.StatePath(env.StateDir) + " (version 1)", Mode: led.LegacyMode})
	}
	if raw, err := os.ReadFile(legacyUmModePath(env)); err == nil {
		if lm, err := umbra.ParseMode(string(raw)); err == nil {
			st.Legacy = append(st.Legacy, umbra.LegacyMode{Source: legacyUmModePath(env), Mode: lm})
		}
	}
	return st, nil
}

func (e *engine) PlanModeChange(sel umbra.Selection) (umbra.ModeChange, error) {
	return e.modeChange(e.detectEnv(), sel)
}

func (e *engine) modeChange(env umbra.Environment, sel umbra.Selection) (umbra.ModeChange, error) {
	if sel.Mode == "" {
		return umbra.ModeChange{}, errors.New("name the Mode to change to: personal or work")
	}
	if _, err := umbra.ParseMode(string(sel.Mode)); err != nil {
		return umbra.ModeChange{}, err
	}
	from, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return umbra.ModeChange{}, err
	}
	led, err := deploy.LoadState(env.StateDir)
	if err != nil {
		return umbra.ModeChange{}, err
	}
	if sel.Theme == "" {
		sel.Theme = led.Theme
	}
	if sel.Theme == "" {
		sel.Theme = umbra.ThemeUmbra
	}

	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return umbra.ModeChange{}, err
	}
	ch := umbra.ModeChange{From: from, To: sel.Mode, Plan: plan}

	keep := make(map[string]bool)
	for _, a := range plan.Actions {
		switch a.Kind {
		case umbra.ActionLinkConfig:
			keep[a.ID] = true
		case umbra.ActionInstallPackage, umbra.ActionInstallTool:
			if !a.NoOp {
				ch.Install = append(ch.Install, a)
			}
		}
	}

	items, err := e.buildDeployItems(env, plan, false)
	if err != nil {
		return ch, err
	}
	entries, err := deploy.Diff(env.StateDir, items)
	if err != nil {
		return ch, err
	}
	for _, d := range entries {
		if d.Status != "unchanged" {
			ch.Configs = append(ch.Configs, d)
		}
	}

	pr, err := deploy.Prune(env.StateDir, keep, true)
	if err != nil {
		return ch, err
	}
	ch.Remove, ch.Restore = pr.Removed, pr.Restored

	// What the old Mode installed and the new one does not select stays on the machine.
	// SkipTools skips installing, it does not unselect, so both Modes are planned without it.
	if from != "" && from != sel.Mode {
		selected, err := installSelection(env, sel, e.bundle)
		if err != nil {
			return ch, err
		}
		old := sel
		old.Mode, old.SkipTools = from, false
		oldPlan, err := domain.BuildPlan(env, old, e.bundle)
		if err != nil {
			return ch, err
		}
		for _, a := range oldPlan.Actions {
			if (a.Kind == umbra.ActionInstallPackage || a.Kind == umbra.ActionInstallTool) && a.NoOp && !selected[a.ID] {
				ch.LeftInstalled = append(ch.LeftInstalled, a)
			}
		}
	}
	return ch, nil
}

// installSelection is the set of package and tool actions a Selection selects, whether or not
// they are installed or skipped for this run.
func installSelection(env umbra.Environment, sel umbra.Selection, b domain.Bundle) (map[string]bool, error) {
	sel.SkipTools = false
	plan, err := domain.BuildPlan(env, sel, b)
	if err != nil {
		return nil, err
	}
	selected := make(map[string]bool)
	for _, a := range plan.Actions {
		if a.Kind == umbra.ActionInstallPackage || a.Kind == umbra.ActionInstallTool {
			selected[a.ID] = true
		}
	}
	return selected, nil
}

func (e *engine) ChangeMode(sel umbra.Selection, opts umbra.ApplyOptions, emit umbra.EventHandler) (umbra.ModeChange, error) {
	env := e.detectEnv()
	ch, err := e.modeChange(env, sel)
	if err != nil {
		return ch, err
	}
	sel.Theme = ch.Plan.Selection.Theme
	res, err := e.apply(env, sel, opts, emit)
	ch.Result = &res
	if err != nil {
		return ch, err
	}
	if opts.DryRun {
		return ch, nil
	}
	keep := make(map[string]bool)
	for _, a := range ch.Plan.Actions {
		if a.Kind == umbra.ActionLinkConfig {
			keep[a.ID] = true
		}
	}
	if _, err := deploy.Prune(env.StateDir, keep, false); err != nil {
		return ch, err
	}
	if err := deploy.WriteMode(env.StateDir, sel.Mode); err != nil {
		return ch, err
	}
	if err := os.Remove(legacyUmModePath(env)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return ch, fmt.Errorf("remove the legacy um mode record: %w", err)
	}
	ch.Applied = true
	return ch, nil
}
