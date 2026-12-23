package ui

import (
	"context"
	"errors"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/media"
)

// background runs work that reports back with messages. Starting one stops the
// one before it.
func (a *App) background(work func(ctx context.Context, task int)) {
	a.stop()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	task := a.task
	a.tasks.Add(1)
	go func() {
		defer a.tasks.Done()
		defer cancel()
		work(ctx, task)
	}()
}

func (a *App) stop() {
	a.task++
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
}

func (a *App) logger(task int) func(string) {
	return func(line string) { a.send(logMsg{task, line}) }
}

// read asks yt-dlp about the link.
func (a *App) read() tea.Cmd {
	url := strings.TrimSpace(a.link.Value())
	a.video, a.readURL, a.problem, a.hidden = media.Video{}, "", "", false
	a.quality = choice{}
	if url == "" || strings.HasPrefix(url, "-") || strings.ContainsAny(url, " \t") || !strings.ContainsAny(url, ".:") {
		a.stop()
		a.enter(stateIdle)
		a.problem = "That doesn't look like a link."
		return nil
	}
	a.log = []string{"$ yt-dlp -J " + url}
	a.enter(stateReading)
	a.background(func(ctx context.Context, task int) {
		video, err := a.backend.Read(ctx, url, a.opt.Extra, a.logger(task))
		a.send(readMsg{task, video, err})
	})
	return nil
}

func (a *App) finishRead(msg readMsg) {
	if msg.err != nil {
		a.enter(stateIdle)
		a.setFocus(linkField)
		a.problem = msg.err.Error()
		return
	}
	a.video, a.readURL = msg.video, strings.TrimSpace(a.link.Value())
	a.quality = choice{index: a.video.Pick(a.opt.Quality)}
	for _, q := range a.video.Qualities {
		a.quality.items = append(a.quality.items, q.Label)
	}
	a.enter(stateReady)
	if a.focus == linkField {
		a.setFocus(fromField)
	}
}

func (a *App) pickedQuality() media.Quality {
	if len(a.video.Qualities) == 0 {
		return media.Quality{}
	}
	return a.video.Qualities[a.quality.index]
}

// makeJob is the download the form describes.
func (a *App) makeJob() media.Job {
	s := a.span()
	job := media.Job{Video: a.video, Quality: a.pickedQuality(), Start: s.start, End: s.end, Dir: a.opt.Dir, Extra: a.opt.Extra}
	job.Exact = a.cut.value() == "Exact" && job.IsClip() && !job.Quality.Audio
	return job
}

// download starts what the form describes. full fetches the whole video first
// and cuts it here, which is slower to finish but more dependable.
func (a *App) download(full bool) {
	job := a.job
	if a.state == stateReady {
		if s := a.span(); !s.ok() {
			a.setFocus(toField)
			if s.startErr != "" {
				a.setFocus(fromField)
			}
			return
		}
		job = a.makeJob()
	}
	job.Full = full && job.IsClip()
	a.job = job
	a.update = download.Update{Fraction: -1}
	a.firstAt, a.slow, a.problem = time.Time{}, false, ""
	a.log = []string{"$ " + job.Command()}
	a.enter(stateWorking)
	a.background(func(ctx context.Context, task int) {
		result, err := a.backend.Fetch(ctx, job, func(u download.Update) { a.send(updateMsg{task, u}) }, a.logger(task))
		a.send(fetchedMsg{task, result, err})
	})
}

func (a *App) progress(u download.Update) {
	if u.Phase != a.update.Phase {
		a.firstAt = time.Time{}
	}
	if a.firstAt.IsZero() && (u.Fraction > 0 || u.At > 0 || u.Bytes > 0) {
		a.firstAt, a.firstPos = time.Now(), u
	}
	a.update = u
}

// rate is how many seconds of video arrive per second.
func (a *App) rate() float64 {
	if a.firstAt.IsZero() {
		return 0
	}
	return (a.update.At - a.firstPos.At).Seconds() / max(time.Since(a.firstAt).Seconds(), 0.1)
}

// watchSpeed offers the full video when a clip crawls.
func (a *App) watchSpeed() {
	if a.state != stateWorking || !a.job.IsClip() || a.job.Full || a.update.Phase > download.Downloading {
		return
	}
	a.slow = time.Since(a.since) > slowAfter && a.rate() < slowRate
}

func (a *App) finishFetch(msg fetchedMsg) {
	if errors.Is(msg.err, context.Canceled) {
		return
	}
	if msg.err != nil {
		a.enter(stateFailed)
		a.problem = msg.err.Error()
		a.addLog(a.problem)
		return
	}
	a.result = msg.result
	a.enter(stateDone)
}
