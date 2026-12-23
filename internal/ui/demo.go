package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/media"
	"github.com/qwrtsdev/spice/internal/setup"
)

// Demo shows every screen with made-up data. It is the real app with a pretend
// backend: nothing is read, downloaded or installed.
type Demo struct {
	opt   Options
	app   *App
	send  func(tea.Msg)
	index int
	size  tea.WindowSizeMsg
}

// demoRows is the space the gallery needs under the app.
const demoRows = 3

// NewDemo builds the gallery.
func NewDemo(opt Options) *Demo {
	d := &Demo{opt: Options{Icons: opt.Icons, NoMotion: opt.NoMotion, Version: opt.Version}, send: func(tea.Msg) {}}
	d.opt.Icons = pickIcons(opt.Icons).name
	d.show(0)
	d.app.ticking = false // the first frame is asked for in Init
	return d
}

// Attach gives the demo a way to report pretend progress.
func (d *Demo) Attach(p *tea.Program) { d.send = p.Send; d.app.send = p.Send }

// Close stops pretend work.
func (d *Demo) Close() { d.app.Close() }

// Saved is empty, because a demo saves nothing.
func (d *Demo) Saved() string { return "" }

func (d *Demo) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, d.app.tick()) }

func (d *Demo) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		d.size = msg
		msg.Height -= demoRows
		_, cmd := d.app.Update(msg)
		return d, cmd
	case tea.KeyPressMsg:
		switch msg.String() {
		case "ctrl+n":
			return d, d.show(d.index + 1)
		case "ctrl+p":
			return d, d.show(d.index - 1)
		case "ctrl+r":
			return d, d.show(d.index)
		case "ctrl+t":
			next := map[string]string{"nerd": "plain", "plain": "ascii", "ascii": "nerd"}
			d.opt.Icons = next[d.opt.Icons]
			d.app.icons = iconSets[d.opt.Icons]
			return d, nil
		}
	}
	_, cmd := d.app.Update(msg)
	return d, cmd
}

func (d *Demo) View() tea.View {
	v := d.app.View()
	if d.app.leaving {
		return v
	}
	name := fmt.Sprintf("demo %d/%d  %s", d.index+1, len(scenes), scenes[d.index].name)
	keys := d.app.hintLine([]hint{{"ctrl+n", "next"}, {"ctrl+p", "back"}, {"ctrl+r", "replay"}, {"ctrl+t", "icons: " + d.opt.Icons}})
	v.Content += "\n\n  " + accentStyle.Render(name) + "\n" + keys
	return v
}

// show builds a fresh app and puts it in the chosen scene.
func (d *Demo) show(i int) tea.Cmd {
	task := 0
	if d.app != nil {
		d.app.stop()
		task = d.app.task // late messages from the last scene must not match this one
	}
	replay := d.app == nil || i == d.index
	d.index = (i + len(scenes)) % len(scenes)
	b := &demoBackend{}
	d.app = newApp(d.opt, b)
	d.app.task, d.app.send = task+1, d.send
	if !replay {
		d.app.opened = time.Time{}
	}
	if d.size.Width > 0 {
		d.app.handle(tea.WindowSizeMsg{Width: d.size.Width, Height: d.size.Height - demoRows})
	}
	scenes[d.index].set(d.app, b)
	return d.app.tick()
}

const demoURL = "https://example.com/watch?v=demo"

var demoVideo = media.Video{
	ID: "demo", Title: "Some Long Livestream ฝึกทำอาหารไทย", Channel: "Channel name", URL: demoURL,
	Duration: 3*time.Hour + 12*time.Minute + 40*time.Second,
	Qualities: []media.Quality{
		{Label: "2160p", Bytes: 14 << 30}, {Label: "1080p", Height: 1080, Bytes: 3 << 30},
		{Label: "720p", Height: 720, Bytes: 3 << 29}, {Label: "360p", Height: 360, Bytes: 1 << 29},
		{Label: "Audio only", Audio: true, Bytes: 180 << 20},
	},
}

var scenes = []struct {
	name string
	set  func(*App, *demoBackend)
}{
	{"First run: tools are missing", func(a *App, b *demoBackend) {
		b.missing = true
		a.tools = b.Check()
		a.enter(stateSetup)
	}},
	{"First run: install by hand", func(a *App, b *demoBackend) {
		b.missing = true
		a.tools = b.Check()
		a.enter(stateSetup)
		a.manual = true
	}},
	{"Setup: everything is there", func(a *App, _ *demoBackend) { a.enter(stateSetup) }},
	{"Empty form", func(*App, *demoBackend) {}},
	{"Reading a link", func(a *App, _ *demoBackend) {
		a.link.SetValue(demoURL)
		a.enter(stateReading)
	}},
	{"Link problem", func(a *App, _ *demoBackend) {
		a.link.SetValue("https://example.com/private")
		a.problem = media.Explain("ERROR: Sign in to confirm your age")
	}},
	{"Video loaded, try the form", func(a *App, _ *demoBackend) { demoForm(a, "30:00", "2:00:00") }},
	{"Full video, exact cut not needed", func(a *App, _ *demoBackend) { demoForm(a, "", "") }},
	{"Wrong times", func(a *App, _ *demoBackend) { demoForm(a, "2:00:00", "1:30:00") }},
	{"Exact cut", func(a *App, _ *demoBackend) {
		demoForm(a, "1:00:00", "1:30:00")
		a.cut.index = 1
		a.setFocus(cutField)
	}},
	{"Starting", func(a *App, _ *demoBackend) {
		demoForm(a, "30:00", "2:00:00")
		a.job = a.makeJob()
		a.enter(stateWorking)
	}},
	{"Downloading, plays to the end", func(a *App, _ *demoBackend) {
		demoForm(a, "30:00", "2:00:00")
		a.download(false)
	}},
	{"Slow clip with the log open", func(a *App, _ *demoBackend) {
		demoWorking(a, 0.12)
		a.since = time.Now().Add(-40 * time.Second)
		a.firstAt = a.since.Add(-3 * time.Hour)
		a.slow, a.showLog = true, true
	}},
	{"Stop? Esc was pressed once", func(a *App, _ *demoBackend) {
		demoWorking(a, 0.4)
		a.armed = time.Now().Add(time.Hour)
	}},
	{"Full video, then cut here", func(a *App, b *demoBackend) {
		demoForm(a, "30:00", "2:00:00")
		a.job = a.makeJob()
		a.enter(stateWorking)
		a.download(true)
	}},
	{"Saved", func(a *App, _ *demoBackend) {
		demoWorking(a, 1)
		a.result = demoResult(a.job)
		a.enter(stateDone)
	}},
	{"Failed", func(a *App, _ *demoBackend) {
		demoWorking(a, 0.55)
		a.enter(stateFailed)
		a.problem = "The file is 0:03 long, not 1:30:00."
	}},
}

func demoForm(a *App, from, to string) {
	a.link.SetValue(demoURL)
	a.from.SetValue(from)
	a.to.SetValue(to)
	a.finishRead(readMsg{video: demoVideo})
}

func demoWorking(a *App, done float64) {
	demoForm(a, "30:00", "2:00:00")
	a.job = a.makeJob()
	a.enter(stateWorking)
	a.log = []string{"$ " + a.job.Command(), "[youtube] demo: Downloading webpage", "[info] demo: Downloading 1 format(s): 401+251",
		"[download] Destination: video.mkv"}
	a.update = download.Update{Phase: download.Downloading, Fraction: done, At: time.Duration(done * float64(a.job.Length()))}
	a.firstAt = time.Now().Add(-90 * time.Second)
}

func demoResult(job media.Job) download.Result {
	return download.Result{Path: job.FileName(".mkv"), Bytes: job.Bytes(), Length: job.Length() + 3*time.Second}
}

type demoBackend struct{ missing bool }

func (b *demoBackend) Check() setup.Status {
	s := setup.Status{Tools: []setup.Tool{
		{Name: "yt-dlp", Why: "downloads videos", Path: "/usr/bin/yt-dlp"},
		{Name: "ffmpeg", Why: "cuts and joins", Path: "/usr/bin/ffmpeg"},
		{Name: "deno", Why: "reads YouTube pages", Path: "/usr/bin/deno", Optional: true},
	}}
	if b.missing {
		s.Tools[0].Path, s.Tools[2].Path = "", ""
	}
	return s
}

func (b *demoBackend) Steps(missing []string) [][]string {
	if len(missing) == 0 {
		return nil
	}
	return [][]string{append([]string{"sudo", "dnf", "install", "-y"}, missing...)}
}

// Command runs Spice itself for its version instead of a package manager.
func (b *demoBackend) Command([]string) *exec.Cmd {
	b.missing = false
	self, _ := os.Executable()
	return exec.Command(self, "--version")
}

func (b *demoBackend) HasX264() bool { return true }

func (b *demoBackend) Open(string) error { return errors.New("this is a demo") }

func (b *demoBackend) Read(ctx context.Context, url string, _ []string, _ func(string)) (media.Video, error) {
	video := demoVideo
	video.URL = url
	return video, pause(ctx, 2*time.Second)
}

func (b *demoBackend) Fetch(ctx context.Context, job media.Job, send func(download.Update), log func(string)) (download.Result, error) {
	play := func(phase download.Phase, length time.Duration, timed bool) error {
		const steps = 60
		for i := range steps + 1 {
			u := download.Update{Phase: phase, Fraction: float64(i) / steps}
			if timed {
				u.At = time.Duration(u.Fraction * float64(job.Length()))
			}
			u.Bytes = int64(u.Fraction * float64(job.Bytes()))
			send(u)
			if err := pause(ctx, length/steps); err != nil {
				return err
			}
		}
		return nil
	}
	log("[demo] pretending to download")
	send(download.Update{Phase: download.Starting, Fraction: -1})
	err := pause(ctx, 1500*time.Millisecond)
	if err == nil {
		err = play(download.Downloading, 6*time.Second, !job.Full)
	}
	if err == nil && job.Full {
		err = play(download.Cutting, 2*time.Second, true)
	}
	if err == nil {
		send(download.Update{Phase: download.Checking, Fraction: -1})
		err = pause(ctx, 600*time.Millisecond)
	}
	return demoResult(job), err
}

func pause(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
