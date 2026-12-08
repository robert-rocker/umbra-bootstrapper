// Package wizard implements Umbra's Elm-architecture interactive TUI on
// Bubble Tea v2, consuming only pkg/umbra.Engine (ADR 0050 Rule A3).
package wizard

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// Screen enumerates the wizard screens.
type Screen int

const (
	ScreenMode Screen = iota
	ScreenTheme
	ScreenReview
	ScreenRunning
	ScreenDone
)

var (
	modeOptions  = []umbra.Mode{umbra.ModePersonal, umbra.ModeWork}
	themeOptions = []umbra.ThemeVariant{umbra.ThemeUmbra, umbra.ThemeVoid, umbra.ThemeLux}
)

type detectedMsg struct {
	env  umbra.Environment
	mode umbra.Mode // the environment's recorded Mode, "" when it has none
	err  error
}

type plannedMsg struct {
	plan umbra.Plan
	err  error
}

type appliedMsg struct {
	res    umbra.ApplyResult
	doctor umbra.DoctorReport
	err    error
}

// Config configures the interactive wizard.
type Config struct {
	Engine       umbra.Engine
	Lang         i18n.Lang
	DryRun       bool
	SkipPackages bool
	SkipTools    bool
}

// Model is the Elm-architecture Bubble Tea v2 model for umbra-tui.
type Model struct {
	eng          umbra.Engine
	tr           i18n.Strings
	screen       Screen
	env          umbra.Environment
	modeIdx      int
	modeLocked   bool // the environment has a Mode; only `umbra mode set` changes it (ADR 0055)
	themeIdx     int
	dryRun       bool
	skipPackages bool
	skipTools    bool
	plan         umbra.Plan
	applyRes     umbra.ApplyResult
	doctor       umbra.DoctorReport
	err          error
	aborted      bool
	width        int
	height       int
}

// New constructs the initial wizard model.
func New(cfg Config) Model {
	return Model{
		eng:          cfg.Engine,
		tr:           i18n.For(cfg.Lang),
		screen:       ScreenMode,
		dryRun:       cfg.DryRun,
		skipPackages: cfg.SkipPackages,
		skipTools:    cfg.SkipTools,
	}
}

// Selection returns the currently selected Mode and theme variant.
func (m Model) Selection() umbra.Selection {
	return umbra.Selection{
		Mode:      modeOptions[m.modeIdx],
		Theme:     themeOptions[m.themeIdx],
		SkipTools: m.skipTools,
	}
}

// Screen returns the current active wizard screen.
func (m Model) Screen() Screen { return m.screen }

// Aborted reports whether the user cancelled before completing apply.
func (m Model) Aborted() bool { return m.aborted }

// Err returns any fatal execution error encountered.
func (m Model) Err() error { return m.err }

// Init kicks off host environment detection via pkg/umbra.Engine.
func (m Model) Init() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	return func() tea.Msg {
		env, err := m.eng.Detect()
		if err != nil {
			return detectedMsg{err: err}
		}
		st, err := m.eng.Mode()
		return detectedMsg{env: env, mode: st.Mode, err: err}
	}
}

// Update advances the Elm state machine.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil

	case detectedMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.env = msg.env
		}
		if msg.mode != "" {
			m.modeLocked = true
			m.modeIdx = slices.Index(modeOptions, msg.mode)
			if m.screen == ScreenMode {
				m.screen = ScreenTheme
			}
		}
		return m, nil

	case plannedMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.plan = msg.plan
		}
		return m, nil

	case appliedMsg:
		m.applyRes = msg.res
		m.doctor = msg.doctor
		m.err = msg.err
		m.screen = ScreenDone
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	}

	return m, nil
}

func (m Model) handleKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c", "q":
		if m.screen != ScreenDone {
			m.aborted = true
		}
		return m, tea.Quit
	}

	switch m.screen {
	case ScreenMode:
		switch key {
		case "up", "k":
			if m.modeIdx > 0 && !m.modeLocked {
				m.modeIdx--
			}
		case "down", "j":
			if m.modeIdx < len(modeOptions)-1 && !m.modeLocked {
				m.modeIdx++
			}
		case "enter":
			m.screen = ScreenTheme
		}

	case ScreenTheme:
		switch key {
		case "up", "k":
			if m.themeIdx > 0 {
				m.themeIdx--
			}
		case "down", "j":
			if m.themeIdx < len(themeOptions)-1 {
				m.themeIdx++
			}
		case "esc":
			m.screen = ScreenMode
		case "enter":
			m.screen = ScreenReview
			m.err = nil
			return m, m.planCmd()
		}

	case ScreenReview:
		switch key {
		case "esc":
			m.screen = ScreenTheme
		case "d":
			m.dryRun = !m.dryRun
		case "enter":
			m.screen = ScreenRunning
			m.err = nil
			return m, m.applyCmd()
		}

	case ScreenDone:
		switch key {
		case "enter", "esc":
			return m, tea.Quit
		}
	}

	return m, nil
}

func (m Model) planCmd() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	sel := m.Selection()
	return func() tea.Msg {
		p, err := m.eng.Plan(sel)
		return plannedMsg{plan: p, err: err}
	}
}

func (m Model) applyCmd() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	sel := m.Selection()
	opts := umbra.ApplyOptions{
		DryRun:       m.dryRun,
		SkipPackages: m.skipPackages,
		SkipTools:    m.skipTools,
	}
	return func() tea.Msg {
		res, err := m.eng.Apply(sel, opts, nil)
		if err != nil {
			return appliedMsg{res: res, err: err}
		}
		doc, derr := m.eng.Doctor(sel)
		return appliedMsg{res: res, doctor: doc, err: derr}
	}
}

// View renders the active screen using the currently highlighted theme variant.
func (m Model) View() tea.View {
	st := palette.For(themeOptions[m.themeIdx])
	var b strings.Builder

	b.WriteString(st.Title.Render("UMBRA") + "  " + st.Subtitle.Render(m.tr.Tagline) + "\n")
	if m.env.Target != "" {
		b.WriteString(st.Muted.Render(fmt.Sprintf("Target: %s (%s/%s) · PM: %s · Shell: %s",
			m.env.Target, m.env.OS, m.env.Arch, orDash(m.env.PackageManager), orDash(m.env.Shell))) + "\n")
	}
	b.WriteString(m.renderSteps(st) + "\n\n")

	var body strings.Builder
	switch m.screen {
	case ScreenMode:
		body.WriteString(st.Title.Render(m.tr.ModeTitle) + "\n\n")
		if m.modeLocked {
			body.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.ModeLocked, modeOptions[m.modeIdx])) + "\n")
		} else {
			m.writeOption(&body, st, m.modeIdx == 0, m.tr.PersonalLabel, m.tr.PersonalDesc)
			m.writeOption(&body, st, m.modeIdx == 1, m.tr.WorkLabel, m.tr.WorkDesc)
		}
		body.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))

	case ScreenTheme:
		body.WriteString(st.Title.Render(m.tr.ThemeTitle) + "\n\n")
		m.writeOption(&body, st, m.themeIdx == 0, "umbra", m.tr.UmbraDesc)
		m.writeOption(&body, st, m.themeIdx == 1, "void", m.tr.VoidDesc)
		m.writeOption(&body, st, m.themeIdx == 2, "lux", m.tr.LuxDesc)
		body.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))

	case ScreenReview:
		body.WriteString(st.Title.Render(m.tr.ReviewTitle) + "\n\n")
		sel := m.Selection()
		modeTag := "apply"
		if m.dryRun {
			modeTag = "dry-run"
		}
		body.WriteString(st.Normal.Render(fmt.Sprintf("Mode: %s  ·  Theme: %s  ·  Run: %s", sel.Mode, sel.Theme, modeTag)) + "\n")
		if m.err != nil {
			body.WriteString(st.Error.Render("Error: "+m.err.Error()) + "\n")
		} else {
			body.WriteString(st.OK.Render(fmt.Sprintf(m.tr.PendingSummary,
				m.plan.PendingCount(), m.plan.NoOpCount(), len(m.plan.Actions))) + "\n\n")
			limit := min(8, len(m.plan.Actions))
			for i := 0; i < limit; i++ {
				a := m.plan.Actions[i]
				tag := "PLAN"
				if a.Kind == umbra.ActionSkip {
					tag = "SKIP"
				} else if a.NoOp {
					tag = "OK  "
				}
				body.WriteString(st.Muted.Render(fmt.Sprintf("  %s  %-24s  %s", tag, a.ID, a.Target)) + "\n")
			}
			if len(m.plan.Actions) > limit {
				body.WriteString(st.Muted.Render(fmt.Sprintf("  ... and %d more action(s)", len(m.plan.Actions)-limit)) + "\n")
			}
		}
		body.WriteString("\n" + st.Muted.Render(m.tr.HelpReview))

	case ScreenRunning:
		body.WriteString(st.Title.Render(m.tr.Applying) + "\n")

	case ScreenDone:
		body.WriteString(st.Title.Render(m.tr.DoneTitle) + "\n\n")
		if m.err != nil {
			body.WriteString(st.Error.Render("Error: "+m.err.Error()) + "\n")
		} else {
			body.WriteString(st.Normal.Render(fmt.Sprintf("Packages: %d · Tools: %d · Configs changed: %d · Unchanged: %d · Backed up: %d",
				m.applyRes.PackagesInstalled, m.applyRes.ToolsInstalled,
				m.applyRes.ConfigsChanged, m.applyRes.ConfigsUnchanged, m.applyRes.ConfigsBackedUp)) + "\n\n")
			if m.doctor.OK() {
				body.WriteString(st.OK.Render(m.tr.DoctorOK) + "\n")
			} else {
				body.WriteString(st.Warn.Render(m.tr.DoctorWarn) + "\n")
			}
		}
		body.WriteString("\n" + st.Muted.Render(m.tr.HelpDone))
	}

	b.WriteString(st.Card.Render(body.String()) + "\n")

	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func (m Model) renderSteps(st palette.Styles) string {
	labels := []string{m.tr.StepMode, m.tr.StepTheme, m.tr.StepReview, m.tr.StepDone}
	active := int(m.screen)
	if active >= len(labels) {
		active = len(labels) - 1
	}
	parts := make([]string, len(labels))
	for i, lbl := range labels {
		if i == active {
			parts[i] = st.StepOn.Render(lbl)
		} else {
			parts[i] = st.StepOff.Render(lbl)
		}
	}
	return strings.Join(parts, st.Muted.Render("  →  "))
}

func (m Model) writeOption(b *strings.Builder, st palette.Styles, selected bool, title, desc string) {
	cursor := "  "
	if selected {
		cursor = "➜ "
		b.WriteString(st.Selected.Render(cursor+title) + "\n")
	} else {
		b.WriteString(st.Normal.Render(cursor+title) + "\n")
	}
	b.WriteString(st.Muted.Render("    "+desc) + "\n")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
