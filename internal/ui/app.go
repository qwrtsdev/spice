// Package ui is the terminal interface.
package ui

import (
	"context"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/media"
	"github.com/qwrtsdev/spice/internal/setup"
)

// Options come from the command line.
type Options struct {
	URL        string
	Start, End string
	Quality    string
	Dir        string
	Icons      string
	NoMotion   bool
	Version    string
	Setup      bool
	Extra      []string // passed straight to yt-dlp
}

type state int

const (
	stateSetup state = iota
	stateIdle
	stateReading
	stateReady
	stateWorking
	stateDone
	stateFailed
)

const (
	slowAfter = 25 * time.Second // when to judge a clip's speed
	slowRate  = 0.7              // times playback speed
	stopWait  = 3 * time.Second  // how long the first Esc stays armed
	logLimit  = 300
)

// App is the whole interface.
type App struct {
	opt     Options
	backend backend
	send    func(tea.Msg)
	icons   icons
	width   int
	height  int

	state   state
	since   time.Time // when the state began
	opened  time.Time // when the app began, for the logo
	ticking bool
	leaving bool

	link, from, to textinput.Model
	quality, cut   choice
	focus          field
	noExact        bool

	video   media.Video
	readURL string // the link that video belongs to
	hidden  bool   // yt-dlp warned that formats may be missing

	task     int // number of the current read or download; older ones are ignored
	cancel   context.CancelFunc
	tasks    sync.WaitGroup
	job      media.Job
	update   download.Update
	firstAt  time.Time // first real progress
	firstPos download.Update
	slow     bool
	armed    time.Time // first Esc while downloading
	result   download.Result
	problem  string
	flash    string
	log      []string
	showLog  bool

	drag     drag
	tools    setup.Status
	setupRow int
	manual   bool
	steps    [][]string
}

type (
	readMsg struct {
		task  int
		video media.Video
		err   error
	}
	updateMsg struct {
		task   int
		update download.Update
	}
	logMsg struct {
		task int
		line string
	}
	fetchedMsg struct {
		task   int
		result download.Result
		err    error
	}
	x264Msg bool
	tickMsg time.Time
)

// New builds the app. Call Attach before running it.
func New(opt Options) *App { return newApp(opt, &realBackend{}) }

func newApp(opt Options, b backend) *App {
	a := &App{
		opt: opt, backend: b, icons: pickIcons(opt.Icons), width: 80, height: 24,
		send: func(tea.Msg) {}, opened: time.Now(),
		link: newInput("paste a video link"),
		from: newInput("start"),
		to:   newInput("end"),
		cut:  choice{items: []string{"Fast", "Exact"}},
	}
	a.link.SetValue(opt.URL)
	a.from.SetValue(opt.Start)
	a.to.SetValue(opt.End)
	a.tools = b.Check()
	a.enter(stateIdle)
	if opt.Setup || !a.tools.Ready() {
		a.enter(stateSetup)
	}
	a.setFocus(linkField)
	a.resize()
	return a
}

// Attach gives the app a way to report progress from the background.
func (a *App) Attach(p *tea.Program) { a.send = p.Send }

// Close stops any running download and waits until its files are gone.
func (a *App) Close() {
	a.stop()
	done := make(chan struct{})
	go func() { a.tasks.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}

// Saved is the path of the finished file, if quitting right after a download.
func (a *App) Saved() string {
	if a.state != stateDone {
		return ""
	}
	return a.result.Path
}

func (a *App) Init() tea.Cmd {
	if a.state == stateSetup {
		return tea.RequestBackgroundColor
	}
	return tea.Batch(tea.RequestBackgroundColor, a.begin())
}

// begin runs once the tools are known to be there.
func (a *App) begin() tea.Cmd {
	cmds := []tea.Cmd{func() tea.Msg { return x264Msg(a.backend.HasX264()) }}
	if strings.TrimSpace(a.link.Value()) != "" {
		cmds = append(cmds, a.read())
	}
	return tea.Batch(cmds...)
}

func (a *App) enter(s state) {
	a.state, a.since = s, time.Now()
	a.armed = time.Time{}
	a.flash = ""
	if s != stateReady {
		a.drag = drag{}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return a, tea.Batch(a.handle(msg), a.tick())
}

func (a *App) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width, a.height = msg.Width, msg.Height
		a.resize()
	case tickMsg:
		a.ticking = false
		a.watchSpeed()
		if !a.armed.IsZero() && time.Since(a.armed) > stopWait {
			a.armed = time.Time{}
		}
	case tea.BackgroundColorMsg:
		setTheme(msg.IsDark())
	case x264Msg:
		if a.noExact = !bool(msg); a.noExact {
			a.cut = choice{items: []string{"Fast"}}
		}
	case installedMsg:
		return a.installed(msg)
	case tea.KeyPressMsg:
		return a.key(msg)
	case tea.PasteMsg:
		return a.paste(msg)
	case tea.MouseClickMsg, tea.MouseMotionMsg, tea.MouseReleaseMsg:
		a.mouse(msg)
	case readMsg:
		if msg.task == a.task {
			a.finishRead(msg)
		}
	case logMsg:
		if msg.task == a.task {
			a.addLog(msg.line)
		}
	case updateMsg:
		if msg.task == a.task && a.state == stateWorking {
			a.progress(msg.update)
		}
	case fetchedMsg:
		if msg.task == a.task && a.state == stateWorking {
			a.finishFetch(msg)
		}
	}
	return nil
}

// tick asks for the next frame, but only while something moves.
func (a *App) tick() tea.Cmd {
	if a.ticking || a.leaving {
		return nil
	}
	wait := time.Duration(0)
	switch {
	case a.ruler().moving(), !a.opt.NoMotion && time.Since(a.opened) < introTime:
		wait = 40 * time.Millisecond
	case a.state == stateWorking:
		wait = time.Second // times and the slow warning still need the clock
	default:
		return nil
	}
	a.ticking = true
	return tea.Tick(wait, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (a *App) resize() {
	room := max(a.width-valueColumn-2, 10)
	a.link.SetWidth(room)
	a.from.SetWidth(min(room, noteColumn-valueColumn-3))
	a.to.SetWidth(min(room, noteColumn-valueColumn-3))
}

func (a *App) setFocus(f field) {
	a.focus = f
	for i, in := range map[field]*textinput.Model{linkField: &a.link, fromField: &a.from, toField: &a.to} {
		if i == f {
			in.Focus()
			in.CursorEnd()
		} else {
			in.CursorStart() // show where a long link begins
			in.Blur()
		}
	}
}

func (a *App) span() span {
	return readSpan(strings.TrimSpace(a.from.Value()), strings.TrimSpace(a.to.Value()), a.video.Duration)
}

func (a *App) addLog(line string) {
	if strings.Contains(line, "formats may be missing") {
		a.hidden = true
	}
	a.log = append(a.log, line)
	if len(a.log) > logLimit {
		a.log = a.log[len(a.log)-logLimit:]
	}
}
