package wizard

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
)

type fakeEngine struct {
	env    umbra.Environment
	mode   umbra.Mode
	plan   umbra.Plan
	res    umbra.ApplyResult
	doctor umbra.DoctorReport
}

func (f *fakeEngine) Detect() (umbra.Environment, error) { return f.env, nil }
func (f *fakeEngine) Plan(sel umbra.Selection) (umbra.Plan, error) {
	p := f.plan
	p.Environment = f.env
	p.Selection = sel
	return p, nil
}
func (f *fakeEngine) Doctor(sel umbra.Selection) (umbra.DoctorReport, error) {
	d := f.doctor
	d.Environment = f.env
	d.Mode = sel.Mode
	return d, nil
}
func (f *fakeEngine) Diff(sel umbra.Selection) (umbra.DiffReport, error) {
	return umbra.DiffReport{Environment: f.env, Selection: sel}, nil
}
func (f *fakeEngine) Apply(sel umbra.Selection, opts umbra.ApplyOptions, _ umbra.EventHandler) (umbra.ApplyResult, error) {
	r := f.res
	r.DryRun = opts.DryRun
	return r, nil
}
func (f *fakeEngine) Mode() (umbra.ModeStatus, error) { return umbra.ModeStatus{Mode: f.mode}, nil }
func (f *fakeEngine) PlanModeChange(sel umbra.Selection) (umbra.ModeChange, error) {
	return umbra.ModeChange{From: f.mode, To: sel.Mode}, nil
}
func (f *fakeEngine) ChangeMode(sel umbra.Selection, _ umbra.ApplyOptions, _ umbra.EventHandler) (umbra.ModeChange, error) {
	f.mode = sel.Mode
	return umbra.ModeChange{To: sel.Mode, Applied: true}, nil
}
func (f *fakeEngine) Uninstall(_ umbra.EventHandler) (umbra.UninstallResult, error) {
	return umbra.UninstallResult{}, nil
}

func press(code rune, text string) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Text: text}
}

func TestWizardFullInteractiveFlow(t *testing.T) {
	eng := &fakeEngine{
		env: umbra.Environment{
			OS: umbra.OSWindows, Arch: "amd64", Target: umbra.TargetWindows,
			PackageManager: "winget", Shell: "pwsh",
		},
		plan: umbra.Plan{
			Actions: []umbra.Action{
				{ID: "cfg:starship", Kind: umbra.ActionLinkConfig, Provider: "deploy", Target: "%USERPROFILE%\\.config\\starship.toml"},
				{ID: "tool:mise:opencode", Kind: umbra.ActionSkip, Provider: "mise", Target: "opencode", NoOp: true},
			},
		},
		res: umbra.ApplyResult{ConfigsChanged: 1},
		doctor: umbra.DoctorReport{
			Checks: []umbra.CheckResult{{Name: "platform", Status: umbra.CheckPass}},
		},
	}

	m := New(Config{Engine: eng, Lang: i18n.EN, DryRun: true})

	// 1. Init -> Detect
	if cmd := m.Init(); cmd != nil {
		var tm tea.Model
		tm, _ = m.Update(cmd())
		m = tm.(Model)
	}
	if m.env.Target != umbra.TargetWindows {
		t.Fatalf("expected detected TargetWindows, got %q", m.env.Target)
	}

	// 2. Mode screen: select "work" (down + enter)
	tm, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = tm.(Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = tm.(Model)
	if m.Screen() != ScreenTheme || m.Selection().Mode != umbra.ModeWork {
		t.Fatalf("expected ScreenTheme+work, got screen=%v mode=%q", m.Screen(), m.Selection().Mode)
	}

	// 3. Theme screen: select "lux" (down, down, enter) -> triggers Plan cmd
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = tm.(Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = tm.(Model)
	var cmd tea.Cmd
	tm, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = tm.(Model)
	if m.Screen() != ScreenReview || m.Selection().Theme != umbra.ThemeLux {
		t.Fatalf("expected ScreenReview+lux, got screen=%v theme=%q", m.Screen(), m.Selection().Theme)
	}
	if cmd == nil {
		t.Fatal("expected plan command")
	}
	tm, _ = m.Update(cmd())
	m = tm.(Model)
	view := m.View().Content
	if !strings.Contains(view, "work") || !strings.Contains(view, "lux") {
		t.Fatalf("review view missing selection:\n%s", view)
	}

	// 4. Confirm Apply -> Done
	tm, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = tm.(Model)
	if m.Screen() != ScreenRunning || cmd == nil {
		t.Fatalf("expected ScreenRunning + apply cmd, got %v", m.Screen())
	}
	tm, _ = m.Update(cmd())
	m = tm.(Model)
	if m.Screen() != ScreenDone || m.Err() != nil {
		t.Fatalf("expected ScreenDone without error, got screen=%v err=%v", m.Screen(), m.Err())
	}
	if !strings.Contains(m.View().Content, "Doctor: all checks passed") {
		t.Fatalf("done view missing doctor ok:\n%s", m.View().Content)
	}
}

func TestWizardSpanishAndQuitAbort(t *testing.T) {
	m := New(Config{Lang: i18n.ES})
	if !strings.Contains(m.View().Content, "Elige el Modo") {
		t.Fatalf("expected Spanish prompt, got:\n%s", m.View().Content)
	}
	tm, cmd := m.Update(press('q', "q"))
	m = tm.(Model)
	if !m.Aborted() || cmd == nil {
		t.Fatalf("expected q to mark Aborted and return tea.Quit")
	}
}

func TestWizardKeepsTheEnvironmentsMode(t *testing.T) {
	eng := &fakeEngine{env: umbra.Environment{OS: umbra.OSLinux, Target: umbra.TargetWSL}, mode: umbra.ModeWork}
	m := New(Config{Engine: eng, Lang: i18n.EN})
	tm, _ := m.Update(m.Init()())
	m = tm.(Model)
	if m.Screen() != ScreenTheme || m.Selection().Mode != umbra.ModeWork {
		t.Fatalf("with a recorded Mode: screen=%v mode=%q; want the theme screen and work", m.Screen(), m.Selection().Mode)
	}

	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = tm.(Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = tm.(Model)
	if m.Screen() != ScreenMode || m.Selection().Mode != umbra.ModeWork {
		t.Fatalf("the Mode screen let the Mode change: screen=%v mode=%q", m.Screen(), m.Selection().Mode)
	}
	if !strings.Contains(m.View().Content, "umbra mode set") {
		t.Fatalf("the Mode screen does not say how to change the Mode:\n%s", m.View().Content)
	}
}
