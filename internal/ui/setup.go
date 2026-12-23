package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
)

type installedMsg struct{ err error }

// canInstall reports whether a known package manager can add what's missing.
func (a *App) canInstall() bool { return len(a.backend.Steps(a.tools.Missing())) > 0 }

func (a *App) setupKey(key string) tea.Cmd {
	missing := len(a.tools.Missing()) > 0
	switch key {
	case "q":
		return a.quit()
	case "esc":
		if a.manual {
			a.manual = false
		} else if a.tools.Ready() {
			return a.leaveSetup()
		}
	case "up", "down", "tab", "shift+tab", "left", "right":
		if missing && !a.manual && a.canInstall() {
			a.setupRow = 1 - a.setupRow
		}
	case "enter":
		switch {
		case !missing:
			return a.leaveSetup()
		case a.manual || !a.canInstall():
			return a.recheck()
		case a.setupRow == 1:
			a.manual = true
		default:
			a.steps = a.backend.Steps(a.tools.Missing())
			return a.installNext()
		}
	}
	return nil
}

func (a *App) leaveSetup() tea.Cmd {
	a.problem = ""
	a.enter(stateIdle)
	return a.begin()
}

func (a *App) recheck() tea.Cmd {
	a.tools = a.backend.Check()
	if len(a.tools.Missing()) == 0 {
		return a.leaveSetup()
	}
	a.problem = "Still missing: " + strings.Join(a.tools.Missing(), ", ")
	return nil
}

// installNext hands the terminal to the package manager, so it can ask for a
// password itself. Spice never sees it.
func (a *App) installNext() tea.Cmd {
	step := a.steps[0]
	a.steps = a.steps[1:]
	return tea.ExecProcess(a.backend.Command(step), func(err error) tea.Msg { return installedMsg{err} })
}

func (a *App) installed(msg installedMsg) tea.Cmd {
	if msg.err == nil && len(a.steps) > 0 {
		return a.installNext()
	}
	cmd := a.recheck()
	if msg.err != nil && a.state == stateSetup {
		a.problem = "The installation did not finish: " + msg.err.Error()
	}
	return cmd
}

// setupView is the setup screen and the keys that work on it.
func (a *App) setupView() (lines []string, hints string) {
	lines = []string{"  " + boldStyle.Render("Setup") + dimStyle.Render("  Spice works with these programs"), ""}
	for _, t := range a.tools.Tools {
		mark, where := okStyle.Render(a.icons.ok), dimStyle.Render(t.Path)
		if t.Path == "" {
			mark, where = errorStyle.Render(a.icons.fail), errorStyle.Render("missing")
			if t.Optional {
				mark, where = warnStyle.Render(a.icons.warn), warnStyle.Render("missing, but advised")
			}
		}
		lines = append(lines, pad(pad("  "+mark+" "+t.Name, valueColumn)+dimStyle.Render(t.Why), 36)+where)
	}
	lines = append(lines, "")

	missing := a.tools.Missing()
	steps := a.backend.Steps(missing)
	commands := func() {
		for _, s := range steps {
			lines = append(lines, "      "+accentStyle.Render(strings.Join(s, " ")))
		}
	}
	var keys []hint
	switch {
	case len(missing) == 0:
		lines = append(lines, "  "+okStyle.Render("Everything is ready."))
		keys = []hint{{"enter", "continue"}}
	case len(steps) == 0:
		lines = append(lines, "  Install these, then press enter: "+strings.Join(missing, ", "))
		lines = append(lines, dimStyle.Render("  https://github.com/yt-dlp/yt-dlp/wiki/Installation"))
		keys = []hint{{"enter", "check again"}}
	case a.manual:
		lines = append(lines, "  Run this in another terminal, then press enter:")
		commands()
		keys = []hint{{"enter", "check again"}, {"esc", "back"}}
	default:
		for i, text := range []string{"Install for me (recommended)", "I'll install them myself"} {
			mark, style := " ", textStyle
			if i == a.setupRow {
				mark, style = a.icons.mark, brightStyle
			}
			lines = append(lines, "  "+style.Render(mark+" "+text))
			if i == 0 {
				commands()
			}
		}
		keys = []hint{{"↑↓", "choose"}, {"enter", "confirm"}}
	}
	lines = append(lines, "")
	if a.problem != "" {
		lines = append(lines, a.warning(errorStyle, a.icons.fail, a.problem)...)
	}
	if len(missing) > 0 && a.tools.Ready() && !a.manual {
		keys = append(keys, hint{"esc", "skip"})
	}
	return lines, a.hintLine(append(keys, hint{"q", "quit"}))
}
