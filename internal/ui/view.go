package ui

import (
	"cmp"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/timecode"
)

// The form never moves: every row keeps its place from the first frame to the last.
const (
	margin      = 2
	labelColumn = 4
	valueColumn = 13
	noteColumn  = 29
	formRows    = 13
	logRows     = 6 // what the log should get at least
	rulerRow    = 6 // from the top of the form
)

// fieldRows is the row of each field from the top of the form, in the order of
// the field constants.
var fieldRows = [fieldCount]int{0, 8, 9, 10, 11}

// View fills the terminal: the form on top, the keys on the last row, and the
// log in between when it is open.
func (a *App) View() tea.View {
	v := tea.NewView("")
	v.AltScreen = true
	if a.leaving {
		return v
	}
	var top, below []string
	var hints string
	if a.state == stateSetup {
		top, hints = a.setupView()
	} else {
		top, below, hints = a.formView(), a.status(), a.hints()
		v.Cursor = a.cursor()
	}
	// In a short window the form gives way, so messages and keys stay visible.
	lines := append(a.header(), top...)
	lines = append(lines[:min(len(lines), max(a.height-len(below)-1, 0))], below...)
	if room := a.height - len(lines) - 1; a.showLog && a.state != stateSetup && room > 1 {
		lines = append(lines, a.logView(room)...)
	}
	for len(lines) < a.height-1 {
		lines = append(lines, "")
	}
	lines = append(lines[:max(a.height-1, 0)], hints)
	for i, l := range lines {
		lines[i] = ansi.Truncate(l, max(a.width, 1), "")
	}
	v.Content = strings.Join(lines, "\n")
	if a.state == stateReady {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// header is the logo, or just the name where the logo would crowd out the form.
func (a *App) header() []string {
	need := logoRows + formRows + 3 // two rows of messages and the keys
	if a.showLog {
		need += logRows
	}
	if a.icons.name == "ascii" || a.width < logoWidth+2*margin || a.height < need {
		return []string{"  " + brightStyle.Render("spice") + " " + dimStyle.Render(a.opt.Version), ""}
	}
	shown := 1.0
	if !a.opt.NoMotion {
		shown = ease(time.Since(a.opened), introTime)
	}
	lines := logo(a.opt.Version, shown, a.width-margin)
	for i, l := range lines {
		lines[i] = "  " + l
	}
	if a.height > need+1 { // room to breathe
		lines = append(append([]string{""}, lines...), "")
	}
	return lines
}

func (a *App) formView() []string {
	r := a.ruler()
	return []string{
		a.row(linkField, "Link", a.link.View(), ""),
		"",
		a.title(),
		a.detail(),
		"",
		"  " + r.labels(),
		"  " + r.line(),
		"",
		a.row(qualityField, "Quality", a.choiceView(a.quality), a.qualityNote()),
		a.row(fromField, "From", a.from.View(), a.fromNote()),
		a.row(toField, "To", a.to.View(), a.toNote()),
		a.row(cutField, "Cut", a.choiceView(a.cut), a.cutNote()),
		"",
	}
}

// cursor sits in the field being edited, also on choices, for screen readers.
func (a *App) cursor() *tea.Cursor {
	if !a.editing() {
		return nil
	}
	cursor := tea.NewCursor(0, 0)
	if in := a.input(); in != nil {
		cursor = in.Cursor()
	}
	cursor.X += valueColumn
	cursor.Y = len(a.header()) + fieldRows[a.focus]
	return cursor
}

// editing reports whether the form takes input right now.
func (a *App) editing() bool {
	return a.state == stateIdle || a.state == stateReading || a.state == stateReady
}

func (a *App) row(f field, label, value, note string) string {
	mark, style := " ", dimStyle
	if a.editing() && a.focus == f {
		mark, style = brightStyle.Render(a.icons.mark), brightStyle
	}
	line := "  " + mark + " " + style.Render(label)
	line = pad(line, valueColumn) + value
	if note != "" {
		line = pad(line, max(noteColumn, ansi.StringWidth(line)+2)) + note
	}
	return line
}

func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-ansi.StringWidth(s), 0))
}

func (a *App) choiceView(c choice) string {
	if len(c.items) == 0 {
		return dimStyle.Render("-")
	}
	side := func(symbol string, more bool) string {
		if more && a.editing() {
			return accentStyle.Render(symbol)
		}
		return dimStyle.Render(symbol)
	}
	return side(a.icons.left, c.index > 0) + " " + c.value() + " " + side(a.icons.right, c.index < len(c.items)-1)
}

func (a *App) title() string {
	switch {
	case a.video.Title != "":
		return "  " + boldStyle.Render(ansi.Truncate(a.video.Title, max(a.width-4, 1), "…"))
	case a.state == stateReading:
		return "  " + dimStyle.Render("Reading the link")
	}
	return "  " + dimStyle.Render("No video yet")
}

func (a *App) detail() string {
	if a.video.Title == "" {
		return ""
	}
	length := "unknown length"
	if a.video.Duration > 0 {
		length = timecode.Format(a.video.Duration)
	}
	if a.video.Live {
		length = "live now, clips may fail until it ends"
	}
	parts := []string{a.icons.clock + " " + length}
	if a.video.Channel != "" {
		parts = append(parts, a.icons.person+" "+a.video.Channel)
	}
	if a.hidden {
		parts = append(parts, "some formats may be hidden, see ctrl+l")
	}
	return "  " + dimStyle.Render(strings.Join(parts, "   "))
}

func (a *App) qualityNote() string {
	if len(a.video.Qualities) == 0 {
		return ""
	}
	var parts []string
	if a.quality.index == 0 && !a.pickedQuality().Audio {
		parts = append(parts, "best available")
	}
	if a.pickedQuality().Audio {
		parts = append(parts, "original format")
	}
	if s := a.span(); s.ok() {
		if n := a.makeJob().Bytes(); n > 0 {
			parts = append(parts, "about "+size(n))
		}
	}
	return dimStyle.Render(strings.Join(parts, "   "))
}

func (a *App) fromNote() string {
	return errorStyle.Render(a.span().startErr)
}

func (a *App) toNote() string {
	s := a.span()
	if s.endErr != "" {
		return errorStyle.Render(s.endErr)
	}
	if n := s.length(a.video.Duration); s.ok() && n > 0 {
		return dimStyle.Render(timecode.Format(n) + " long")
	}
	return ""
}

func (a *App) cutNote() string {
	note := "may start a few seconds early"
	switch {
	case a.video.Title != "" && !a.makeJob().IsClip():
		note = "not needed for the full video"
	case a.pickedQuality().Audio:
		note = "audio needs no exact cut"
	case a.noExact:
		note = "Exact needs an ffmpeg with x264"
	case a.cut.value() == "Exact":
		note = "starts on the frame, slower"
	}
	return dimStyle.Render(note)
}

// ruler collects what the line should show right now.
func (a *App) ruler() ruler {
	r := ruler{
		icons: a.icons, width: max(a.width-2*margin, 12),
		duration: a.video.Duration, age: time.Since(a.since), motion: !a.opt.NoMotion,
		fraction: max(a.update.Fraction, 0),
	}
	if s := a.span(); s.ok() {
		r.start, r.end = s.start, s.end
	}
	switch a.state {
	case stateReading:
		r.mode = rulerReading
	case stateReady:
		r.mode = rulerReady
	case stateWorking:
		r.mode = rulerWorking
		switch a.update.Phase {
		case download.Starting:
			r.mode = rulerStarting
		case download.Joining, download.Checking:
			r.fraction = 1
		}
	case stateDone:
		r.mode, r.fraction = rulerSaved, 1
	case stateFailed:
		r.mode = rulerFailed
	}
	return r
}

func (a *App) status() []string {
	switch a.state {
	case stateReading:
		return []string{"  Asking yt-dlp about the link"}
	case stateWorking:
		lines := []string{"  " + a.workingStatus()}
		if a.slow {
			lines = append(lines, a.warning(warnStyle, a.icons.warn, "This clip is slow. The full video may be faster: press f")...)
		}
		if !a.armed.IsZero() {
			lines = append(lines, a.warning(warnStyle, a.icons.warn, "Press esc again to stop and delete the unfinished part")...)
		}
		return lines
	case stateDone:
		facts := []string{size(a.result.Bytes)}
		if a.result.Length > 0 {
			facts = append(facts, timecode.Format(a.result.Length.Round(time.Second))+" long")
		}
		if a.flash != "" {
			facts = append(facts, a.flash)
		}
		return []string{
			"  " + okStyle.Render(a.icons.ok+" Saved") + "  " + dimStyle.Render(strings.Join(facts, "   ")),
			"  " + a.shorten(filepath.Base(a.result.Path)),
		}
	case stateFailed:
		return a.warning(errorStyle, a.icons.fail, a.problem)
	}
	if a.problem != "" {
		return a.warning(errorStyle, a.icons.fail, a.problem)
	}
	if a.flash != "" {
		return []string{"  " + okStyle.Render(a.flash)}
	}
	// In a narrow window the note beside a time is cut off, so say it here.
	if s := a.span(); !s.ok() && noteColumn+len(s.startErr+s.endErr) > a.width {
		return a.warning(errorStyle, a.icons.fail, cmp.Or(s.startErr, s.endErr))
	}
	if a.state == stateIdle && len(a.tools.Missing()) > 0 {
		return a.warning(dimStyle, a.icons.warn, "YouTube may need deno. Run spice --setup to add it.")
	}
	return []string{""}
}

func (a *App) shorten(s string) string {
	return ansi.Truncate(s, max(a.width-4, 1), "…")
}

// warning wraps a message, because error texts can be long.
func (a *App) warning(style lipgloss.Style, icon, text string) []string {
	var out []string
	for i, l := range strings.Split(ansi.Wrap(text, max(a.width-6, 10), ""), "\n") {
		if i == 0 {
			l = icon + " " + l
		} else {
			l = "  " + l
		}
		out = append(out, "  "+style.Render(l))
	}
	return out
}

func (a *App) workingStatus() string {
	u := a.update
	name := map[download.Phase]string{
		download.Starting: "Starting", download.Downloading: "Downloading", download.Joining: "Joining video and audio",
		download.Cutting: "Cutting your clip", download.Checking: "Checking the file",
	}[u.Phase]
	if a.job.Full && u.Phase == download.Downloading {
		name = "Downloading the full video"
	}
	parts := []string{name}
	if u.Fraction >= 0 && (u.Phase == download.Downloading || u.Phase == download.Cutting) {
		parts = append(parts, brightStyle.Render(fmt.Sprintf("%d%%", int(math.Floor(u.Fraction*100)))))
	}
	var facts []string
	if u.At > 0 {
		at := timecode.Format(u.At.Truncate(time.Second))
		if n := a.job.Length(); n > 0 {
			at += " of " + timecode.Format(n)
		}
		facts = append(facts, at)
	} else if u.Bytes > 0 {
		facts = append(facts, size(u.Bytes))
	}
	if busy := time.Since(a.firstAt); !a.firstAt.IsZero() && busy > 2*time.Second {
		if u.At > 0 {
			facts = append(facts, fmt.Sprintf("%.1fx speed", a.rate()))
		} else if n := float64(u.Bytes-a.firstPos.Bytes) / busy.Seconds(); n > 0 {
			facts = append(facts, size(int64(n))+"/s")
		}
		if done := u.Fraction - max(a.firstPos.Fraction, 0); done > 0.005 && u.Fraction < 1 {
			left := time.Duration(float64(busy) / done * (1 - u.Fraction))
			facts = append(facts, timecode.Format(left.Round(time.Second))+" left")
		}
	}
	return strings.Join(append(parts, dimStyle.Render(strings.Join(facts, "   "))), "  ")
}

// hint is a key and what it does.
type hint struct{ key, does string }

// hints lists only the keys that work right now.
func (a *App) hints() string {
	var keys []hint
	switch a.state {
	case stateIdle:
		keys = []hint{{"enter", "read link"}, {"tab", "next"}}
	case stateReading:
		keys = []hint{{"esc", "cancel"}}
	case stateReady:
		keys = []hint{{"enter", "download"}, {"tab", "next"}}
		switch a.focus {
		case fromField, toField:
			keys = append(keys, hint{"↑↓", "5 s"}, hint{"pgup/pgdn", "1 min"})
		case qualityField, cutField:
			keys = append(keys, hint{"←→", "change"})
		}
		keys = append(keys, hint{"ctrl+y", "copy command"})
	case stateWorking:
		if a.slow {
			keys = append(keys, hint{"f", "full video"})
		}
		keys = append(keys, hint{"esc esc", "stop"}, hint{"ctrl+l", "log"})
	case stateDone:
		keys = []hint{{"o", "open"}, {"n", "new clip"}, {"q", "quit"}}
	case stateFailed:
		keys = []hint{{"r", "try again"}}
		if a.canFetchFull() {
			keys = append(keys, hint{"f", "full video, cut here"})
		}
		keys = append(keys, hint{"esc", "edit"}, hint{"ctrl+l", "log"})
	}
	if a.state != stateDone {
		keys = append(keys, hint{"ctrl+c", "quit"})
	}
	return a.hintLine(keys)
}

// hintLine drops the last keys when they don't fit.
func (a *App) hintLine(keys []hint) string {
	line := " "
	for _, k := range keys {
		if a.icons.name == "ascii" {
			k.key = strings.NewReplacer("↑↓", "up/down", "←→", "left/right").Replace(k.key)
		}
		next := " " + accentStyle.Render(k.key) + " " + dimStyle.Render(k.does) + "  "
		if ansi.StringWidth(line+next) > a.width {
			break
		}
		line += next
	}
	return line
}

// logView fills at most room rows.
func (a *App) logView(room int) []string {
	if len(a.log) == 0 {
		return []string{"", "  " + dimStyle.Render("nothing in the log yet")}
	}
	wrap := func(lines []string) (rows []string) {
		for _, l := range lines {
			for _, row := range strings.Split(ansi.Wrap(l, max(a.width-4, 10), ""), "\n") {
				rows = append(rows, "  "+dimStyle.Render(row))
			}
		}
		return rows
	}
	// The first line is the command itself; keep it in sight.
	out := append([]string{""}, wrap(a.log[:1])...)
	out = out[:min(len(out), room)]
	room -= len(out)
	rest := wrap(a.log[max(len(a.log)-room, 1):])
	return append(out, rest[max(len(rest)-room, 0):]...)
}

func size(n int64) string {
	const mb = 1 << 20
	switch f := float64(n); {
	case f >= 1000*mb:
		return fmt.Sprintf("%.1f GB", f/(1<<30))
	case f >= 10*mb:
		return fmt.Sprintf("%.0f MB", f/mb)
	case f >= mb:
		return fmt.Sprintf("%.1f MB", f/mb)
	}
	return fmt.Sprintf("%d KB", cmp.Or(n/1024, 1))
}
