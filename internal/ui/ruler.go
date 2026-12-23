package ui

import (
	"math"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/qwrtsdev/spice/internal/timecode"
)

type rulerMode int

const (
	rulerEmpty    rulerMode = iota // no video yet
	rulerReading                   // a light runs along the line and back
	rulerReady                     // the clip is marked; draws itself once
	rulerStarting                  // a light passes through the clip
	rulerWorking                   // the clip fills, with a moving shine
	rulerSaved                     // the outside is trimmed away
	rulerFailed
)

const (
	drawTime = 450 * time.Millisecond
	trimTime = 600 * time.Millisecond
)

// ruler draws the video as a line with the clip marked on it. It holds no state
// of its own, so the same values always give the same picture.
type ruler struct {
	icons    icons
	width    int
	mode     rulerMode
	duration time.Duration // 0 when unknown
	start    time.Duration
	end      time.Duration // 0 means the end of the video
	fraction float64
	age      time.Duration // time since the mode began
	motion   bool
}

// moving reports whether the next frame would look different.
func (r ruler) moving() bool {
	if !r.motion {
		return false
	}
	switch r.mode {
	case rulerReading, rulerStarting, rulerWorking:
		return true
	case rulerReady:
		return r.age < drawTime
	case rulerSaved:
		return r.age < trimTime
	}
	return false
}

func (r ruler) cell(t time.Duration) int {
	x := t.Seconds() / r.duration.Seconds() * float64(r.width-1)
	return min(max(int(math.Round(x)), 0), r.width-1)
}

// timeAt is the time under a cell, rounded so that dragging gives tidy numbers.
func (r ruler) timeAt(x int) time.Duration {
	x = min(max(x, 0), r.width-1)
	if x == r.width-1 {
		return r.duration
	}
	step := time.Second
	if perCell := r.duration / time.Duration(r.width); perCell > 5*time.Second {
		step = 5 * time.Second
	}
	return (time.Duration(float64(r.duration) * float64(x) / float64(r.width-1))).Round(step)
}

// clip is the marked part in cells. Without a known length it is the whole line.
func (r ruler) clip() (lo, hi int) {
	if r.duration <= 0 {
		return 0, r.width - 1
	}
	lo, hi = r.cell(r.start), r.width-1
	if r.end > 0 {
		hi = r.cell(r.end)
	}
	if hi <= lo { // always leave room for both ends
		lo = min(lo, r.width-2)
		hi = lo + 1
	}
	return lo, hi
}

func (r ruler) line() string {
	lo, hi := r.clip()
	marked := r.mode > rulerReading && (r.duration > 0 || r.mode >= rulerStarting)
	filled := lo + int(math.Round(r.fraction*float64(hi-lo+1)))
	var out strings.Builder
	var run strings.Builder
	var runStyle lipgloss.Style
	last := -1
	flush := func() {
		if run.Len() > 0 {
			out.WriteString(runStyle.Render(run.String()))
			run.Reset()
		}
	}
	for x := range r.width {
		glyph, style, id := r.icons.track, dimStyle, 0
		if marked && x >= lo && x <= hi {
			glyph, style, id = r.clipCell(x, lo, hi, filled)
		} else if r.outsideHidden(x, lo, hi) {
			glyph = " "
		}
		if r.mode == rulerReading && r.motion {
			if near := abs(x - bounce(r.age, 1600*time.Millisecond, r.width)); near <= 1 {
				glyph, style, id = r.icons.fill, brightStyle, 1
			} else if near <= 4 {
				style, id = accentStyle, 2
			}
		}
		if r.mode == rulerReady && r.motion && float64(x) > ease(r.age, drawTime)*float64(r.width) {
			glyph = " "
		}
		if id != last { // one escape sequence per run of equal cells
			flush()
			runStyle, last = style, id
		}
		run.WriteString(glyph)
	}
	flush()
	return out.String()
}

func (r ruler) clipCell(x, lo, hi, filled int) (string, lipgloss.Style, int) {
	glyph := r.icons.fill
	switch {
	case x == lo:
		glyph = r.icons.open
	case x == hi:
		glyph = r.icons.close
	}
	edge := x == lo || x == hi
	switch r.mode {
	case rulerSaved:
		return glyph, okStyle, 3
	case rulerStarting:
		if r.motion && abs(x-lo-sweep(r.age, time.Second, hi-lo+6)+3) <= 2 {
			return glyph, brightStyle, 1
		}
		filled = lo
	case rulerFailed, rulerWorking:
	default:
		if edge {
			return glyph, brightStyle, 1
		}
		return glyph, accentStyle, 2
	}
	if x >= filled {
		if !edge {
			return r.icons.waiting, faintAccent, 4
		}
		return glyph, accentStyle, 2
	}
	if r.mode == rulerFailed {
		return glyph, errorStyle, 5
	}
	if r.motion && abs(x-lo-sweep(r.age, 1800*time.Millisecond, filled-lo+12)+3) <= 1 {
		return glyph, boldStyle, 6
	}
	return glyph, accentStyle, 2
}

// outsideHidden trims the line from both ends towards the clip after saving.
func (r ruler) outsideHidden(x, lo, hi int) bool {
	if r.mode != rulerSaved {
		return false
	}
	p := 1.0
	if r.motion {
		p = ease(r.age, trimTime)
	}
	return float64(x) < p*float64(lo) || float64(r.width-1-x) < p*float64(r.width-1-hi)
}

// labels is the row of times above the line.
func (r ruler) labels() string {
	if r.duration <= 0 || r.mode <= rulerReading {
		return ""
	}
	lo, hi := r.clip()
	from, to := timecode.Format(r.start), timecode.Format(r.duration)
	if r.end > 0 {
		to = timecode.Format(r.end)
	}
	left := min(lo, r.width-len(from))
	right := max(hi+1-len(to), 0)
	if left+len(from)+1 > right { // too close: write them as one
		from, to = from+" - "+to, ""
		left = min(max((lo+hi+1-len(from))/2, 0), max(r.width-len(from), 0))
		right = left + len(from)
	}
	style := accentStyle
	if r.mode == rulerSaved {
		style = okStyle
	}
	zero, total := "0:00", timecode.Format(r.duration)
	var out strings.Builder
	used := 0
	put := func(x int, s string, st lipgloss.Style) {
		if s != "" && x >= used {
			out.WriteString(strings.Repeat(" ", x-used) + st.Render(s))
			used = x + len(s)
		}
	}
	if r.mode != rulerSaved && len(zero)+2 <= left {
		put(0, zero, dimStyle)
	}
	put(left, from, style)
	put(right, to, style)
	if r.mode != rulerSaved && r.width-len(total) >= used+2 {
		put(r.width-len(total), total, dimStyle)
	}
	return out.String()
}

// ease goes from 0 to 1, quickly at first.
func ease(age, total time.Duration) float64 {
	left := 1 - min(max(age.Seconds()/total.Seconds(), 0), 1)
	return 1 - left*left*left
}

func sweep(age, period time.Duration, cells int) int {
	return int(float64(age%period) / float64(period) * float64(cells))
}

func bounce(age, period time.Duration, cells int) int {
	x := sweep(age, period, 2*cells)
	return min(x, 2*cells-1-x)
}

func abs(n int) int { return max(n, -n) }
