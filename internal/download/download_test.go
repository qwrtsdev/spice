//go:build !windows

package download

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qwrtsdev/spice/internal/media"
)

// These tests use the real yt-dlp and ffmpeg on a small local website.

var (
	site  string
	tools Tools
)

func TestMain(m *testing.M) {
	os.Exit(func() int {
		for name, path := range map[string]*string{"yt-dlp": &tools.YtDlp, "ffmpeg": &tools.FFmpeg, "ffprobe": &tools.FFprobe} {
			*path, _ = exec.LookPath(name)
		}
		if tools.YtDlp == "" || tools.FFmpeg == "" || tools.FFprobe == "" {
			return m.Run()
		}
		dir, err := os.MkdirTemp("", "spice-test-")
		if err != nil {
			panic(err)
		}
		defer os.RemoveAll(dir)
		out, err := exec.Command(tools.FFmpeg, "-v", "error",
			"-f", "lavfi", "-i", "testsrc=size=640x360:rate=10:duration=90", "-f", "lavfi", "-i", "sine=duration=90",
			"-map", "0:v", "-map", "0:v", "-map", "1:a", "-c:v", "libx264", "-preset", "ultrafast", "-g", "50", "-s:v:1", "320x180", "-c:a", "aac",
			"-f", "hls", "-hls_time", "5", "-hls_playlist_type", "vod", "-master_pl_name", "master.m3u8",
			"-var_stream_map", "v:0,agroup:a v:1,agroup:a a:0,agroup:a", filepath.Join(dir, "s%v.m3u8")).CombinedOutput()
		if err != nil {
			panic(string(out))
		}
		out, err = exec.Command(tools.FFmpeg, "-v", "error", "-i", filepath.Join(dir, "s0.m3u8"), "-i", filepath.Join(dir, "s2.m3u8"),
			"-c", "copy", "-movflags", "+faststart", filepath.Join(dir, "one.mp4")).CombinedOutput()
		if err != nil {
			panic(string(out))
		}
		files := http.FileServer(http.Dir(dir))
		mux := http.NewServeMux()
		mux.Handle("/", files)
		mux.HandleFunc("/slow/", func(w http.ResponseWriter, r *http.Request) {
			http.StripPrefix("/slow", files).ServeHTTP(&slowWriter{w, r.Context()}, r)
		})
		server := httptest.NewServer(mux)
		defer server.Close()
		site = server.URL
		return m.Run()
	}())
}

type slowWriter struct {
	http.ResponseWriter
	ctx context.Context
}

func (s *slowWriter) Write(p []byte) (int, error) {
	const chunk = 2048
	n := 0
	for len(p) > 0 {
		select {
		case <-s.ctx.Done():
			return n, s.ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		c := min(chunk, len(p))
		if _, err := s.ResponseWriter.Write(p[:c]); err != nil {
			return n, err
		}
		n, p = n+c, p[c:]
	}
	return n, nil
}

func read(t *testing.T, path string) media.Video {
	t.Helper()
	if site == "" {
		t.Skip("yt-dlp or ffmpeg is missing")
	}
	v, err := tools.Read(context.Background(), site+path, nil, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func fetch(t *testing.T, job media.Job) (Result, []Update) {
	t.Helper()
	job.Dir = t.TempDir()
	var updates []Update
	var log []string
	res, err := tools.Fetch(context.Background(), job, func(u Update) { updates = append(updates, u) }, func(s string) { log = append(log, s) })
	if err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(log, "\n"))
	}
	onlyFile(t, job.Dir, filepath.Base(res.Path))
	return res, updates
}

func onlyFile(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, _ := os.ReadDir(dir)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Errorf("folder holds %q; want %q", names, want)
	}
}

func height(t *testing.T, path string) string {
	out, _ := exec.Command(tools.FFprobe, "-v", "error", "-select_streams", "v", "-show_entries", "stream=height", "-of", "csv=p=0", path).Output()
	return strings.TrimSpace(string(out))
}

func TestClipFromStream(t *testing.T) {
	t.Parallel()
	v := read(t, "/master.m3u8")
	if len(v.Qualities) != 3 || v.Qualities[0].Label != "360p" || v.Qualities[1].Label != "180p" {
		t.Fatalf("qualities: %+v", v.Qualities)
	}
	res, updates := fetch(t, media.Job{Video: v, Quality: v.Qualities[1], Start: 20 * time.Second, End: 50 * time.Second})
	if h := height(t, res.Path); h != "180" {
		t.Errorf("height %s", h)
	}
	if !strings.Contains(res.Path, "0.20-0.50 180p") {
		t.Errorf("name %q", res.Path)
	}
	moved := false
	for _, u := range updates {
		moved = moved || (u.Phase == Downloading && u.At > 0 && u.Fraction > 0)
	}
	if !moved {
		t.Errorf("no progress seen: %+v", updates)
	}
}

func TestExactClip(t *testing.T) {
	t.Parallel()
	v := read(t, "/one.mp4")
	res, _ := fetch(t, media.Job{Video: v, Quality: v.Qualities[0], Start: 22 * time.Second, End: 32 * time.Second, Exact: true})
	if d := (res.Length - 10*time.Second).Abs(); d > 300*time.Millisecond {
		t.Errorf("exact clip is %v long", res.Length)
	}
}

func TestAudioOnly(t *testing.T) {
	t.Parallel()
	v := read(t, "/master.m3u8")
	res, _ := fetch(t, media.Job{Video: v, Quality: v.Qualities[v.Pick("audio")], Start: 10 * time.Second, End: 40 * time.Second})
	if h := height(t, res.Path); h != "" {
		t.Errorf("audio file has a picture %s high", h)
	}
}

func TestFullThenCut(t *testing.T) {
	t.Parallel()
	v := read(t, "/one.mp4")
	for _, exact := range []bool{false, true} {
		res, updates := fetch(t, media.Job{Video: v, Quality: v.Qualities[0], Start: 22 * time.Second, End: 32 * time.Second, Full: true, Exact: exact})
		if d := (res.Length - 10*time.Second).Abs(); d > 6*time.Second {
			t.Errorf("clip is %v long", res.Length)
		}
		cut := false
		for _, u := range updates {
			cut = cut || u.Phase == Cutting
		}
		if !cut {
			t.Error("the full video was not cut")
		}
	}
}

func TestStopLeavesNothing(t *testing.T) {
	t.Parallel()
	v := read(t, "/one.mp4")
	v.URL = site + "/slow/one.mp4"
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(4*time.Second, cancel)
	_, err := tools.Fetch(ctx, media.Job{Video: v, Quality: v.Qualities[0], Start: 20 * time.Second, End: 60 * time.Second, Dir: dir}, func(Update) {}, func(string) {})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	onlyFile(t, dir)
	if out, _ := exec.Command("pgrep", "-f", dir).Output(); len(out) > 0 {
		t.Errorf("programs still running: %s", out)
	}
}

func TestBrokenFileIsCaught(t *testing.T) {
	t.Parallel()
	v := read(t, "/one.mp4")
	fake := filepath.Join(t.TempDir(), "yt-dlp")
	script := "#!/bin/sh\nwhile [ \"$1\" != -o ]; do shift; done\nout=$(dirname \"$2\")\nhead -c 262 /dev/zero > \"$out/video.mkv\"\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	broken := tools
	broken.YtDlp = fake
	dir := t.TempDir()
	_, err := broken.Fetch(context.Background(), media.Job{Video: v, Quality: v.Qualities[0], Start: time.Second, End: 9 * time.Second, Dir: dir}, func(Update) {}, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("err = %v", err)
	}
	onlyFile(t, dir)
}

func TestBadLink(t *testing.T) {
	t.Parallel()
	if site == "" {
		t.Skip("yt-dlp or ffmpeg is missing")
	}
	_, err := tools.Read(context.Background(), site+"/nothing.mp4", nil, func(string) {})
	if err == nil || !strings.Contains(err.Error(), "Nothing was found") {
		t.Errorf("err = %v", err)
	}
}

func TestFullProgressJoinsStreams(t *testing.T) {
	var got []float64
	r := newReader(media.Job{Quality: media.Quality{Bytes: 100}}, func(u Update) { got = append(got, u.Fraction) }, func(string) {})
	for _, s := range []string{"v 40 80 NA", "v 80 80 NA", "a 0 20 NA", "a 20 20 NA"} {
		r.line(marker + " " + s)
	}
	want := []float64{0.4, 0.8, 0.8, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v; want %v", got, want)
		}
	}
}
