package ui

import (
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
)

func (a *App) key(msg tea.KeyPressMsg) tea.Cmd {
	key := msg.String()
	a.flash = ""
	switch key {
	case "ctrl+c":
		return a.quit()
	case "ctrl+l":
		a.showLog = !a.showLog
		return nil
	}
	switch a.state {
	case stateSetup:
		return a.setupKey(key)
	case stateWorking:
		a.workingKey(key)
		return nil
	case stateDone:
		return a.doneKey(key)
	case stateFailed:
		return a.failedKey(key)
	}
	return a.formKey(key, msg)
}

func (a *App) quit() tea.Cmd {
	a.leaving = true
	a.stop()
	return tea.Quit
}

func (a *App) formKey(key string, msg tea.KeyPressMsg) tea.Cmd {
	switch key {
	case "tab":
		a.setFocus((a.focus + 1) % fieldCount)
		return nil
	case "shift+tab":
		a.setFocus((a.focus + fieldCount - 1) % fieldCount)
		return nil
	case "enter":
		if a.state == stateReady {
			a.download(false)
			return nil
		}
		if a.state == stateIdle {
			return a.read()
		}
		return nil
	case "esc":
		if a.state == stateReading {
			a.stop()
			a.enter(stateIdle)
			a.setFocus(linkField)
		}
		return nil
	case "ctrl+y":
		if a.state != stateReady || !a.span().ok() {
			return nil
		}
		a.flash = "Copied the yt-dlp command"
		return tea.SetClipboard(a.makeJob().Command())
	}

	switch a.focus {
	case qualityField, cutField:
		by := map[string]int{"up": -1, "left": -1, "down": 1, "right": 1}[key]
		if a.focus == cutField {
			a.cut.move(by)
		} else if by != 0 && len(a.quality.items) > 0 {
			a.quality.move(by)
			a.opt.Quality = a.quality.value() // keep it for the next video
		}
		return nil
	case fromField, toField:
		steps := map[string]time.Duration{"up": 5 * time.Second, "down": -5 * time.Second, "pgup": time.Minute, "pgdown": -time.Minute}
		if by, ok := steps[key]; ok {
			empty := time.Duration(0)
			if a.focus == toField {
				empty = a.video.Duration
			}
			stepTime(a.input(), by, empty, a.video.Duration)
			return nil
		}
	}
	return a.edit(msg)
}

func (a *App) input() *textinput.Model {
	switch a.focus {
	case linkField:
		return &a.link
	case fromField:
		return &a.from
	case toField:
		return &a.to
	}
	return nil
}

// edit passes a key or a paste to the text field in use.
func (a *App) edit(msg tea.Msg) tea.Cmd {
	in := a.input()
	if in == nil {
		return nil
	}
	var cmd tea.Cmd
	*in, cmd = in.Update(msg)
	if a.focus == linkField {
		a.linkChanged()
	}
	return cmd
}

// linkChanged forgets the video when the link no longer points to it.
func (a *App) linkChanged() {
	url := strings.TrimSpace(a.link.Value())
	if a.state == stateReading || (a.state == stateReady && url != a.readURL) {
		a.stop()
		a.video.Duration, a.video.Title, a.quality = 0, "", choice{}
		a.enter(stateIdle)
	}
	a.problem = ""
}

// paste reads a pasted link straight away, whichever field is active.
func (a *App) paste(msg tea.PasteMsg) tea.Cmd {
	if a.state != stateIdle && a.state != stateReading && a.state != stateReady {
		return nil
	}
	text := strings.TrimSpace(msg.Content)
	if strings.Contains(text, "://") || (a.focus == linkField && a.link.Value() == "" && strings.Contains(text, ".")) {
		first, _, _ := strings.Cut(text, "\n")
		a.setFocus(linkField)
		a.link.SetValue(strings.TrimSpace(first))
		a.link.CursorEnd()
		return a.read()
	}
	return a.edit(msg)
}

func (a *App) workingKey(key string) {
	switch key {
	case "esc":
		if a.armed.IsZero() {
			a.armed = time.Now()
			return
		}
		a.stop()
		a.backToForm()
		a.flash = "Stopped"
	case "f":
		if a.slow {
			a.download(true)
		}
	}
}

func (a *App) doneKey(key string) tea.Cmd {
	switch key {
	case "o":
		if err := a.backend.Open(a.result.Path); err != nil {
			a.flash = "No app could open it"
		}
	case "n", "esc":
		a.backToForm()
		a.setFocus(fromField)
	case "q", "enter":
		return a.quit()
	}
	return nil
}

func (a *App) failedKey(key string) tea.Cmd {
	switch key {
	case "r", "enter":
		a.download(a.job.Full)
	case "f":
		if a.canFetchFull() {
			a.download(true)
		}
	case "esc", "n":
		a.backToForm()
	case "q":
		return a.quit()
	}
	return nil
}

// backToForm returns to the form as it was left, without drawing the line again.
func (a *App) backToForm() {
	a.enter(stateReady)
	a.since = time.Time{}
	a.problem = ""
}

func (a *App) canFetchFull() bool { return a.job.IsClip() && !a.job.Full }
