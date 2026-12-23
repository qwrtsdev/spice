package download

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// grace is how long a program gets to stop before it is asked harder.
const grace = 2 * time.Second

// run starts cmd in its own process group and waits. When ctx ends, the whole
// group is stopped, so an ffmpeg started by yt-dlp goes with it.
func run(ctx context.Context, cmd *exec.Cmd) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1", "PYTHONIOENCODING=utf-8")
	ownGroup(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			stopGroup(cmd.Process.Pid, done)
		case <-done:
		}
	}()
	err := cmd.Wait()
	close(done)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// runLines runs a program and hands over every line it prints. Progress lines
// end in a carriage return, so that counts as a line end too.
func runLines(ctx context.Context, onLine func(string), name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out := &lineWriter{emit: onLine}
	cmd.Stdout, cmd.Stderr = out, out
	err := run(ctx, cmd)
	out.flush()
	return err
}

// runOutput runs a program and returns what it printed to stdout and stderr.
func runOutput(ctx context.Context, name string, args ...string) (stdout []byte, stderr string, err error) {
	var out, errs bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stdout, cmd.Stderr = io.Writer(&out), &errs
	err = run(ctx, cmd)
	return out.Bytes(), errs.String(), err
}

type lineWriter struct {
	buf  []byte
	emit func(string)
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexAny(w.buf, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		w.send(w.buf[:i])
		w.buf = w.buf[i+1:]
	}
}

func (w *lineWriter) flush() {
	w.send(w.buf)
	w.buf = nil
}

func (w *lineWriter) send(line []byte) {
	if s := strings.TrimSpace(string(line)); s != "" {
		w.emit(s)
	}
}
