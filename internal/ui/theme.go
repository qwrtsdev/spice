package ui

import "charm.land/lipgloss/v2"

// Only the terminal's own 16 colours are used, so Spice follows its theme.
var (
	textStyle   = lipgloss.NewStyle()
	boldStyle   = lipgloss.NewStyle().Bold(true)
	dimStyle    = lipgloss.NewStyle().Faint(true)
	accentStyle = lipgloss.NewStyle().Foreground(lipgloss.Cyan)
	brightStyle = accentStyle.Bold(true)
	faintAccent = accentStyle.Faint(true)
	okStyle     = lipgloss.NewStyle().Foreground(lipgloss.Green)
	warnStyle   = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	errorStyle  = lipgloss.NewStyle().Foreground(lipgloss.Red)
)
