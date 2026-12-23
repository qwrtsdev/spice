package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Spice is turmeric: one yellow for the logo, your clip and the field you're in.
// Status colours come from the terminal's own palette, except warnings, which
// are orange so they can't be taken for the accent.
var (
	textStyle = lipgloss.NewStyle()
	boldStyle = lipgloss.NewStyle().Bold(true)
	dimStyle  = lipgloss.NewStyle().Faint(true)
	okStyle   = lipgloss.NewStyle().Foreground(lipgloss.Green)

	accentStyle, brightStyle, faintAccent, warnStyle, errorStyle lipgloss.Style

	// The logo gets one shade per row, which stays clean with 256 colours too.
	// The powder darkens as it flies off.
	logoStyles   []lipgloss.Style
	powderStyles []lipgloss.Style
)

func init() { setTheme(true) }

// setTheme picks shades that stay readable on a dark or a light terminal.
func setTheme(dark bool) {
	pick := lipgloss.LightDark(dark)
	accent := pick(lipgloss.Color("#8A5A00"), lipgloss.Color("#FFC83D"))
	accentStyle = lipgloss.NewStyle().Foreground(accent)
	brightStyle = accentStyle.Bold(true)
	faintAccent = accentStyle.Faint(true)
	warnStyle = lipgloss.NewStyle().Foreground(pick(lipgloss.Color("#B23C00"), lipgloss.Color("#FF8A3D")))
	errorStyle = lipgloss.NewStyle().Foreground(lipgloss.Red)

	light := pick(lipgloss.Color("#A87400"), lipgloss.Color("#FFF08A"))
	deep := pick(lipgloss.Color("#A34700"), lipgloss.Color("#F7981D"))
	logoStyles = ramp(logoRows, light, accent, deep)
	powderStyles = ramp(logoFull-logoWidth, accent, deep, pick(lipgloss.Color("#B98A5A"), lipgloss.Color("#8A4B12")))
}

func ramp(steps int, stops ...color.Color) []lipgloss.Style {
	var out []lipgloss.Style
	for _, c := range lipgloss.Blend1D(steps, stops...) {
		out = append(out, lipgloss.NewStyle().Foreground(c))
	}
	return out
}
