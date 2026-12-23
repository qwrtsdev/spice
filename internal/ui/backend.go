package ui

import (
	"context"
	"os/exec"
	"runtime"

	"github.com/qwrtsdev/spice/internal/download"
	"github.com/qwrtsdev/spice/internal/media"
	"github.com/qwrtsdev/spice/internal/setup"
)

// backend is everything that touches the outside world. The demo swaps in one
// that only pretends.
type backend interface {
	Check() setup.Status
	Steps(missing []string) [][]string
	Command(step []string) *exec.Cmd
	HasX264() bool
	Read(ctx context.Context, url string, extra []string, log func(string)) (media.Video, error)
	Fetch(ctx context.Context, job media.Job, send func(download.Update), log func(string)) (download.Result, error)
	Open(path string) error
}

type realBackend struct{ tools download.Tools }

func (b *realBackend) Check() setup.Status {
	s := setup.Check()
	b.tools = s.Use
	return s
}

func (b *realBackend) Steps(missing []string) [][]string { return setup.Steps(missing) }

func (b *realBackend) Command(step []string) *exec.Cmd { return exec.Command(step[0], step[1:]...) }

func (b *realBackend) HasX264() bool { return setup.HasX264(b.tools.FFmpeg) }

func (b *realBackend) Read(ctx context.Context, url string, extra []string, log func(string)) (media.Video, error) {
	return b.tools.Read(ctx, url, extra, log)
}

func (b *realBackend) Fetch(ctx context.Context, job media.Job, send func(download.Update), log func(string)) (download.Result, error) {
	return b.tools.Fetch(ctx, job, send, log)
}

func (b *realBackend) Open(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
