// Package palette provides Lip Gloss v2 styles for Umbra's three color variants
// (umbra, void, lux), matching brand/tokens/umbra.json (ADR 0025, ADR 0050).
package palette

import (
	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Styles holds the resolved Lip Gloss styles for one theme variant.
type Styles struct {
	Variant   umbra.ThemeVariant
	Bg        string
	Title     lipgloss.Style
	Subtitle  lipgloss.Style
	Card      lipgloss.Style
	Selected  lipgloss.Style
	Normal    lipgloss.Style
	Muted     lipgloss.Style
	OK        lipgloss.Style
	Warn      lipgloss.Style
	Error     lipgloss.Style
	StepOn    lipgloss.Style
	StepOff   lipgloss.Style
}

// For builds Lip Gloss v2 styles for the requested Umbra theme variant.
func For(v umbra.ThemeVariant) Styles {
	var bg, surface, border, fg, fgMuted, accent, accent2, ok, warn, errCol string
	switch v {
	case umbra.ThemeVoid:
		bg, surface, border = "#07060D", "#0E0B1A", "#241E3D"
		fg, fgMuted = "#E8E4F7", "#8A84A8"
		accent, accent2 = "#8F73FF", "#FF4FAE"
		ok, warn, errCol = "#3DF5A0", "#FFC857", "#FF5C7A"
	case umbra.ThemeLux:
		bg, surface, border = "#F7F5FE", "#EAE7F8", "#D2CDE4"
		fg, fgMuted = "#171329", "#6A6486"
		accent, accent2 = "#7050D9", "#C90080"
		ok, warn, errCol = "#067849", "#886305", "#C7214D"
	default:
		v = umbra.ThemeUmbra
		bg, surface, border = "#0E0B1A", "#171329", "#241E3D"
		fg, fgMuted = "#E8E4F7", "#8A84A8"
		accent, accent2 = "#8F73FF", "#FF4FAE"
		ok, warn, errCol = "#3DF5A0", "#FFC857", "#FF5C7A"
	}

	return Styles{
		Variant:  v,
		Bg:       bg,
		Title:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent)),
		Subtitle: lipgloss.NewStyle().Foreground(lipgloss.Color(fgMuted)),
		Card: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(border)).
			Background(lipgloss.Color(surface)).
			Foreground(lipgloss.Color(fg)).
			Padding(1, 2),
		Selected: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent2)),
		Normal:   lipgloss.NewStyle().Foreground(lipgloss.Color(fg)),
		Muted:    lipgloss.NewStyle().Foreground(lipgloss.Color(fgMuted)),
		OK:       lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(ok)),
		Warn:     lipgloss.NewStyle().Foreground(lipgloss.Color(warn)),
		Error:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(errCol)),
		StepOn:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent2)),
		StepOff:  lipgloss.NewStyle().Foreground(lipgloss.Color(fgMuted)),
	}
}
