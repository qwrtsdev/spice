package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// drag is the clip end being moved with the mouse.
type drag struct {
	active bool
	end    bool // moving To instead of From
}

func (a *App) mouse(msg tea.Msg) {
	if a.state != stateReady {
		return
	}
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			a.press(msg.X, msg.Y)
		}
	case tea.MouseMotionMsg:
		if a.drag.active {
			a.dragTo(msg.X)
		}
	case tea.MouseReleaseMsg:
		a.drag.active = false
	}
}

// press handles a click on a row of the form.
func (a *App) press(x, y int) {
	row := y - len(a.header())
	for f, r := range fieldRows {
		if r == row {
			a.setFocus(field(f))
			return
		}
	}
	if (row != rulerRow && row != rulerRow-1) || a.video.Duration <= 0 || !a.span().ok() {
		return
	}
	lo, hi := a.ruler().clip()
	at := x - margin
	a.drag = drag{active: true, end: abs(at-hi) < abs(at-lo) || at > hi}
	a.dragTo(x)
}

func (a *App) dragTo(x int) {
	const smallest = time.Second
	s, at := a.span(), a.ruler().timeAt(x-margin)
	if a.drag.end {
		a.setFocus(toField)
		if at = max(at, s.start+smallest); at >= a.video.Duration {
			a.to.SetValue("")
			return
		}
		setTime(&a.to, at)
		return
	}
	a.setFocus(fromField)
	if at = min(at, s.start+s.length(a.video.Duration)-smallest); at <= 0 {
		a.from.SetValue("")
		return
	}
	setTime(&a.from, at)
}
