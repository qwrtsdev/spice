package ui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/media"
)

// quickBackend answers at once and lets a test decide how a download goes.
type quickBackend struct {
	demoBackend
	fetch func(ctx context.Context, job media.Job, send func(download.Update)) (download.Result, error)
}

func (b *quickBackend) Read(_ context.Context, url string, _ []string, _ func(string)) (media.Video, error) {
	if strings.Contains(url, "bad") {
		return media.Video{}, errors.New("no such video")
	}
	v := demoVideo
	v.URL = url
	return v, nil
}

func (b *quickBackend) Fetch(ctx context.Context, job media.Job, send func(download.Update), _ func(string)) (download.Result, error) {
	return b.fetch(ctx, job, send)
}

type rig struct {
	t    *testing.T
	app  *App
	back *quickBackend
	msgs chan tea.Msg
}

func newRig(t *testing.T, opt Options) *rig {
	opt.Icons, opt.NoMotion = "ascii", true
	r := &rig{t: t, back: &quickBackend{}, msgs: make(chan tea.Msg, 100)}
	r.back.fetch = func(_ context.Context, job media.Job, _ func(download.Update)) (download.Result, error) {
		return demoResult(job), nil
	}
	r.app = newApp(opt, r.back)
	r.app.send = func(m tea.Msg) { r.msgs <- m }
	r.app.Update(tea.WindowSizeMsg{Width: 90, Height: 40})
	t.Cleanup(r.app.Close)
	return r
}

func (r *rig) keys(names ...string) {
	special := map[string]tea.KeyPressMsg{
		"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape}, "tab": {Code: tea.KeyTab},
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "pgup": {Code: tea.KeyPgUp}, "right": {Code: tea.KeyRight},
		"ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
	}
	for _, name := range names {
		if k, ok := special[name]; ok {
			r.app.Update(k)
			continue
		}
		for _, c := range name {
			r.app.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
		}
	}
}

func (r *rig) until(want state) {
	r.t.Helper()
	timeout := time.After(3 * time.Second)
	for r.app.state != want {
		select {
		case m := <-r.msgs:
			r.app.Update(m)
		case <-timeout:
			r.t.Fatalf("still in state %d, want %d\n%s", r.app.state, want, r.screen())
		}
	}
}

func (r *rig) screen() string { return ansi.Strip(r.app.View().Content) }

func (r *rig) see(want ...string) {
	r.t.Helper()
	for _, w := range want {
		if !strings.Contains(r.screen(), w) {
			r.t.Errorf("can't see %q in\n%s", w, r.screen())
		}
	}
}

func TestPasteMarkAndDownload(t *testing.T) {
	r := newRig(t, Options{Quality: "800"})
	var got media.Job
	r.back.fetch = func(_ context.Context, job media.Job, _ func(download.Update)) (download.Result, error) {
		got = job
		return demoResult(job), nil
	}
	r.app.Update(tea.PasteMsg{Content: " https://x.test/v\n"})
	r.until(stateReady)
	r.keys("30:00", "tab", "2h", "up", "pgup")
	r.see("Some Long Livestream", "< 720p >", "2:01:05", "1:31:05 long")
	r.keys("enter")
	r.until(stateDone)
	if got.Start != 30*time.Minute || got.End != 2*time.Hour+65*time.Second || got.Quality.Height != 720 || got.Video.URL != "https://x.test/v" {
		t.Errorf("job = %+v", got)
	}
	r.see("+ Saved", "[demo].mkv")
	r.keys("n")
	r.see("2:01:05", "enter download")
}

func TestWrongInputIsExplained(t *testing.T) {
	r := newRig(t, Options{})
	r.keys("nonsense", "enter")
	r.see("doesn't look like a link")
	r.keys("ctrl+u", "https://x.test/bad", "enter")
	r.until(stateIdle)
	for r.app.problem == "" {
		r.app.Update(<-r.msgs)
	}
	r.see("no such video")
	r.keys("ctrl+u", "https://x.test/v", "enter")
	r.until(stateReady)
	r.keys("5:00:00", "enter")
	r.see("the video is only 3:12:40 long")
	r.keys("ctrl+u", "10:00", "tab", "5:00", "enter")
	r.see("must be later than From")
	if r.app.state != stateReady {
		t.Error("a wrong time must not start a download")
	}
}

func TestStopNeedsTwoPresses(t *testing.T) {
	r := newRig(t, Options{URL: "https://x.test/v", Start: "1:00", End: "2:00"})
	stopped := make(chan struct{})
	r.back.fetch = func(ctx context.Context, _ media.Job, _ func(download.Update)) (download.Result, error) {
		<-ctx.Done()
		close(stopped)
		return download.Result{}, ctx.Err()
	}
	r.app.Init()
	r.until(stateReady)
	r.keys("enter", "esc")
	if r.app.state != stateWorking {
		t.Fatal("one Esc must not stop a download")
	}
	r.see("Press esc again")
	r.keys("esc")
	<-stopped
	r.app.Update(<-r.msgs) // the late answer changes nothing
	if r.app.state != stateReady {
		t.Errorf("state = %d", r.app.state)
	}
	r.see("Stopped")
}

func TestSlowClipOffersFullVideo(t *testing.T) {
	r := newRig(t, Options{URL: "https://x.test/v", Start: "1:00", End: "2:00"})
	jobs := make(chan media.Job, 2)
	r.back.fetch = func(ctx context.Context, job media.Job, _ func(download.Update)) (download.Result, error) {
		jobs <- job
		if job.Full {
			return download.Result{}, errors.New("The file is broken.")
		}
		<-ctx.Done()
		return download.Result{}, ctx.Err()
	}
	r.app.Init()
	r.until(stateReady)
	r.keys("enter", "f")
	if (<-jobs).Full {
		t.Fatal("full video without being asked")
	}
	r.app.since = time.Now().Add(-slowAfter - time.Second)
	r.app.Update(tickMsg(time.Now()))
	r.see("This clip is slow")
	r.keys("f")
	if !(<-jobs).Full {
		t.Error("f should fetch the full video")
	}
	r.until(stateFailed)
	r.see("The file is broken.", "r try again")
}

func TestDragMovesTheNearestEnd(t *testing.T) {
	r := newRig(t, Options{URL: "https://x.test/v", Start: "1:00:00", End: "2:00:00"})
	r.app.Init()
	r.until(stateReady)
	top := len(r.app.header())
	ruler := r.app.ruler()
	_, hi := ruler.clip()
	r.app.Update(tea.MouseClickMsg{X: hi + margin, Y: top + rulerRow, Button: tea.MouseLeft})
	r.app.Update(tea.MouseMotionMsg{X: margin + 60, Y: top + rulerRow, Button: tea.MouseLeft})
	r.app.Update(tea.MouseReleaseMsg{})
	if want := ruler.timeAt(60); r.app.span().end != want || r.app.span().start != time.Hour {
		t.Errorf("span = %+v; want end %v", r.app.span(), want)
	}
	r.app.Update(tea.MouseMotionMsg{X: margin, Y: 0})
	if r.app.span().start != time.Hour {
		t.Error("moving after letting go must do nothing")
	}
	r.app.Update(tea.MouseClickMsg{X: 20, Y: top + fieldRows[cutField], Button: tea.MouseLeft})
	if r.app.focus != cutField {
		t.Error("a click should focus the row")
	}
}

func TestSetupAppearsOnlyWhenNeeded(t *testing.T) {
	r := newRig(t, Options{})
	if r.app.state != stateIdle {
		t.Error("setup shown although everything is there")
	}
	r.back.missing = true
	r.app = newApp(Options{Icons: "ascii"}, r.back)
	r.see("Install for me (recommended)", "sudo dnf install -y yt-dlp deno")
	r.keys("down", "enter")
	r.see("Run this in another terminal")
	r.keys("enter")
	r.see("Still missing: yt-dlp, deno")
	r.back.missing = false
	r.keys("enter")
	if r.app.state != stateIdle {
		t.Error("setup should close once the tools are there")
	}
}

func TestEverySceneFillsTheTerminal(t *testing.T) {
	d := NewDemo(Options{Icons: "nerd"})
	defer d.Close()
	for i := range scenes {
		for _, size := range []tea.WindowSizeMsg{{Width: 1, Height: 1}, {Width: 46, Height: 12}, {Width: 80, Height: 24}, {Width: 220, Height: 60}} {
			d.show(i)
			d.app.handle(size)
			d.app.showLog = true
			lines := strings.Split(d.app.View().Content, "\n")
			if len(lines) != size.Height {
				t.Errorf("%s at %v: %d rows", scenes[i].name, size, len(lines))
			}
			for _, line := range lines {
				if got := ansi.StringWidth(line); got > size.Width {
					t.Errorf("%s at %v: a line is %d wide", scenes[i].name, size, got)
				}
			}
			last := lines[len(lines)-1]
			if size.Height == 12 && !strings.Contains(last, "e") {
				t.Errorf("%s: no keys on the last row: %q", scenes[i].name, last)
			}
		}
	}
}

// The mouse and the cursor find fields by row, so the rows must be right.
func TestRowsMatchTheForm(t *testing.T) {
	r := newRig(t, Options{URL: "https://x.test/v", Version: "9.9"})
	r.app.Init()
	r.until(stateReady)
	lines := strings.Split(r.screen(), "\n")
	if !strings.HasPrefix(lines[0], "  spice 9.9") {
		t.Errorf("header %q", lines[0])
	}
	lines = lines[len(r.app.header()):]
	for f, name := range []string{"Link", "Quality", "From", "To", "Cut"} {
		if !strings.Contains(lines[fieldRows[f]], name) {
			t.Errorf("row %d is %q, not %s", fieldRows[f], lines[fieldRows[f]], name)
		}
	}
	if !strings.Contains(lines[rulerRow], "[=") {
		t.Errorf("ruler %q", lines[rulerRow])
	}
}

func TestLogo(t *testing.T) {
	for i, row := range logoPixels {
		if len(row) != logoWidth {
			t.Errorf("pixel row %d is %d wide", i, len(row))
		}
	}
	if len(logoPixels) != 2*logoRows || len(logoGrains) != logoRows {
		t.Errorf("%d pixel rows, %d powder rows", len(logoPixels), len(logoGrains))
	}
	for _, g := range logoGrains {
		if n := len([]rune(g)); n > logoFull-logoWidth {
			t.Errorf("powder %q is %d wide", g, n)
		}
	}
}
