package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// drag tracks the mouse on the ruler. The mouse reports screen rows, but Spice
// sits somewhere in the middle of the terminal, so a click first asks where the
// cursor is. That tells which row of the form was hit.
type drag struct {
	waiting bool // for the cursor position
	active  bool
	down    bool
	x, y    int
	end     bool // moving To instead of From
}

func (a *App) mouse(msg tea.Msg) tea.Cmd {
	if a.state != stateReady {
		return nil
	}
	d := &a.drag
	switch msg := msg.(type) {
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			*d = drag{waiting: true, down: true, x: msg.X, y: msg.Y}
			return tea.RequestCursorPosition
		}
	case tea.MouseMotionMsg:
		if d.down {
			d.x = msg.X
		}
		if d.active {
			a.dragTo(d.x)
		}
	case tea.MouseReleaseMsg:
		d.down, d.active = false, false
	case tea.CursorPositionMsg:
		if d.waiting {
			d.waiting = false
			a.press(d.y - (msg.Y - a.cursorY))
		}
	}
	return nil
}

// press handles a click on a row of the form.
func (a *App) press(row int) {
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
	x := a.drag.x - margin
	a.drag.end = abs(x-hi) < abs(x-lo) || x > hi
	a.drag.active = a.drag.down
	a.dragTo(a.drag.x)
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
