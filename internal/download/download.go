// Package download drives yt-dlp and ffmpeg and checks what they produce.
package download

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/qwrtsdev/spice/internal/media"
	"github.com/qwrtsdev/spice/internal/timecode"
)

// Tools are the programs to call.
type Tools struct {
	YtDlp   string
	FFmpeg  string
	FFprobe string
	// Runtime is the --js-runtimes value, empty when yt-dlp finds one itself.
	Runtime string
}

// Result is a finished file.
type Result struct {
	Path   string
	Bytes  int64
	Length time.Duration
}

// Read asks yt-dlp about a link. log gets its warnings.
func (t Tools) Read(ctx context.Context, url string, extra []string, log func(string)) (media.Video, error) {
	args := []string{"-J", "--no-playlist", "--playlist-items", "1", "--no-colors", "-S", media.Prefer}
	args = append(append(args, extra...), "--", url)
	out, errs, err := t.ytDlpOutput(ctx, args)
	for _, line := range strings.Split(errs, "\n") {
		if line = media.Clean(line); line != "" {
			log(line)
		}
	}
	if ctx.Err() != nil {
		return media.Video{}, ctx.Err()
	}
	if err != nil {
		return media.Video{}, explain(err, errs)
	}
	return media.ParseVideo(out, url)
}

// ytDlpOutput retries without --js-runtimes, which older versions don't know.
func (t Tools) ytDlpOutput(ctx context.Context, args []string) ([]byte, string, error) {
	out, errs, err := runOutput(ctx, t.YtDlp, append(t.runtimeFlags(), args...)...)
	if err != nil && t.Runtime != "" && unknownRuntimeFlag(errs) {
		return runOutput(ctx, t.YtDlp, args...)
	}
	return out, errs, err
}

func (t Tools) runtimeFlags() []string {
	if t.Runtime == "" {
		return nil
	}
	return []string{"--js-runtimes", t.Runtime}
}

func unknownRuntimeFlag(output string) bool {
	return strings.Contains(output, "no such option: --js-runtimes")
}

// Fetch downloads a job, checks it and moves it into place. Unfinished files
// live in a hidden folder that is always removed.
func (t Tools) Fetch(ctx context.Context, job media.Job, send func(Update), log func(string)) (Result, error) {
	if err := os.MkdirAll(job.Dir, 0o755); err != nil {
		return Result{}, fmt.Errorf("can't use that folder: %w", err)
	}
	tmp, err := os.MkdirTemp(job.Dir, ".spice-")
	if err != nil {
		return Result{}, fmt.Errorf("can't write in that folder: %w", err)
	}
	defer os.RemoveAll(tmp)
	if tmp, err = filepath.Abs(tmp); err != nil {
		return Result{}, err
	}

	r := newReader(job, send, log)
	r.phase(Starting)
	if err := t.ytDlp(ctx, job, tmp, r); err != nil {
		return Result{}, err
	}
	file, err := largest(tmp)
	if err != nil {
		return Result{}, err
	}
	if job.Full && job.IsClip() {
		r.phase(Cutting)
		if file, err = t.cut(ctx, job, file, r); err != nil {
			return Result{}, err
		}
	}

	r.phase(Checking)
	length, err := t.check(ctx, job, file)
	if err != nil {
		return Result{}, err
	}
	info, err := os.Stat(file)
	if err != nil {
		return Result{}, err
	}
	final := unused(filepath.Join(job.Dir, job.FileName(filepath.Ext(file))))
	if err := os.Rename(file, final); err != nil {
		return Result{}, fmt.Errorf("can't save the file: %w", err)
	}
	return Result{Path: final, Bytes: info.Size(), Length: length}, nil
}

func (t Tools) ytDlp(ctx context.Context, job media.Job, tmp string, r *reader) error {
	args := append(job.Args(), "--no-playlist", "--ffmpeg-location", t.FFmpeg,
		"-o", filepath.Join(tmp, "video.%(ext)s"))
	args = append(append(args, progressFlags...), "--", job.Video.URL)

	output, err := capture(ctx, r, t.YtDlp, append(t.runtimeFlags(), args...))
	if err != nil && t.Runtime != "" && unknownRuntimeFlag(output) {
		output, err = capture(ctx, r, t.YtDlp, args)
	}
	return explain(err, output)
}

// cut takes the clip out of a complete local video.
func (t Tools) cut(ctx context.Context, job media.Job, file string, r *reader) (string, error) {
	out := filepath.Join(filepath.Dir(file), "clip"+filepath.Ext(file))
	args := []string{"-hide_banner", "-nostdin", "-ss", seconds(job.Start), "-i", file}
	if length := job.Length(); length > 0 {
		args = append(args, "-t", seconds(length))
	}
	if job.Exact && !job.Quality.Audio {
		args = append(args, media.ExactCodec...)
	} else {
		args = append(args, "-c", "copy")
	}
	output, err := capture(ctx, r, t.FFmpeg, append(args, out))
	return out, explain(err, output)
}

// check makes sure the file is a real video (or audio) of about the right length,
// because yt-dlp can report success for a broken one.
func (t Tools) check(ctx context.Context, job media.Job, file string) (time.Duration, error) {
	out, _, err := runOutput(ctx, t.FFprobe, "-v", "error", "-of", "json",
		"-show_entries", "format=duration:stream=codec_type", file)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	var info struct {
		Streams []struct {
			Type string `json:"codec_type"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err != nil || json.Unmarshal(out, &info) != nil {
		return 0, errors.New("The file is broken.")
	}
	kind := "video"
	if job.Quality.Audio {
		kind = "audio"
	}
	found := false
	for _, s := range info.Streams {
		found = found || s.Type == kind
	}
	if !found {
		return 0, fmt.Errorf("The file is broken: it has no %s.", kind)
	}
	secs, _ := strconv.ParseFloat(info.Format.Duration, 64)
	got, want := time.Duration(secs*float64(time.Second)), job.Length()
	if want > 0 && (got-want).Abs() > max(15*time.Second, want/20) {
		return 0, fmt.Errorf("The file is %s long, not %s.",
			timecode.Format(got.Round(time.Second)), timecode.Format(want.Round(time.Second)))
	}
	// A short clip fits inside the 15 seconds above, so nothing at all needs its own test.
	if want > 0 && got < min(want/2, time.Second) {
		return 0, errors.New("The file is broken: it is empty.")
	}
	return got, nil
}

// capture runs a program through the reader and keeps the end of its output.
func capture(ctx context.Context, r *reader, name string, args []string) (string, error) {
	var tail []string
	err := runLines(ctx, func(s string) {
		if tail = append(tail, s); len(tail) > 60 {
			tail = slices.Delete(tail, 0, 1)
		}
		r.line(s)
	}, name, args...)
	return strings.Join(tail, "\n"), err
}

func explain(err error, output string) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	return errors.New(media.Explain(cmp.Or(output, err.Error())))
}

// largest finds the download, ignoring extras such as thumbnails or subtitles
// that someone's own yt-dlp settings may add.
func largest(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	best, size := "", int64(-1)
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && info.Mode().IsRegular() && info.Size() > size {
			best, size = filepath.Join(dir, e.Name()), info.Size()
		}
	}
	if best == "" {
		return "", errors.New("yt-dlp finished without saving a file.")
	}
	return best, nil
}

// unused adds a number rather than replacing a file that is already there.
func unused(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			return path
		} else if i > 9999 {
			return path
		}
		path = fmt.Sprintf("%s (%d)%s", base, i, ext)
	}
}

func seconds(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', 3, 64)
}
