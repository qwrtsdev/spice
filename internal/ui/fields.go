package ui

import (
	"cmp"
	"time"

	"charm.land/bubbles/v2/textinput"

	"github.com/qwrtsdev/spice/internal/timecode"
)

// field is a row of the form, top to bottom.
type field int

const (
	linkField field = iota
	qualityField
	fromField
	toField
	cutField
	fieldCount
)

// choice is a "‹ value ›" picker.
type choice struct {
	items []string
	index int
}

func (c *choice) move(by int) {
	c.index = min(max(c.index+by, 0), max(len(c.items)-1, 0))
}

func (c choice) value() string {
	if len(c.items) == 0 {
		return ""
	}
	return c.items[c.index]
}

func newInput(placeholder string) textinput.Model {
	in := textinput.New()
	in.Prompt = ""
	in.Placeholder = placeholder
	in.SetVirtualCursor(false)
	in.SetStyles(textinput.Styles{
		Focused: textinput.StyleState{Text: textStyle, Placeholder: dimStyle},
		Blurred: textinput.StyleState{Text: textStyle, Placeholder: dimStyle},
		Cursor:  textinput.CursorStyle{Blink: true},
	})
	return in
}

// stepTime moves a time field. An empty field counts from its default.
func stepTime(in *textinput.Model, by, empty, limit time.Duration) {
	at := empty
	if in.Value() != "" {
		var err error
		if at, err = timecode.Parse(in.Value()); err != nil {
			return // leave a half-typed time alone
		}
	}
	at = max(at+by, 0)
	if limit > 0 {
		at = min(at, limit)
	}
	setTime(in, at)
}

func setTime(in *textinput.Model, at time.Duration) {
	in.SetValue(timecode.Format(at))
	in.CursorEnd()
}

// span is the clip as typed, with what is wrong with each end.
type span struct {
	start, end       time.Duration // end 0 means the end of the video
	startErr, endErr string
}

func (s span) ok() bool { return s.startErr == "" && s.endErr == "" }

func readSpan(from, to string, duration time.Duration) span {
	var s span
	tooLong := "the video is only " + timecode.Format(duration) + " long"
	if from != "" {
		at, err := timecode.Parse(from)
		switch {
		case err != nil:
			s.startErr = err.Error()
		case duration > 0 && at >= duration:
			s.startErr = tooLong
		default:
			s.start = at
		}
	}
	if to != "" {
		at, err := timecode.Parse(to)
		switch {
		case err != nil:
			s.endErr = err.Error()
		case duration > 0 && at > duration:
			s.endErr = tooLong
		case at <= s.start:
			s.endErr = "must be later than From"
		default:
			s.end = at
		}
	}
	return s
}

// length is how long the clip is, or 0 when that can't be known.
func (s span) length(duration time.Duration) time.Duration {
	return max(cmp.Or(s.end, duration)-s.start, 0)
}
