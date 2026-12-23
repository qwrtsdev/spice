package media

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func job() Job {
	v := Video{ID: "id1", Title: "Some: Stream", URL: "https://x.test/?v=1&t=2", Duration: 3 * time.Hour}
	return Job{Video: v, Quality: Quality{Label: "1080p"}, Start: 30 * time.Minute, End: 2 * time.Hour}
}

func TestCommand(t *testing.T) {
	want := `yt-dlp -f "bv*+ba/b" --merge-output-format mkv -S res,fps,hdr:12,proto:m3u8 ` +
		`--download-sections "*30:00-2:00:00" "https://x.test/?v=1&t=2"`
	if got := job().Command(); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := quote("a'$b", false); got != `'a'\''$b'` {
		t.Errorf("quote = %s", got)
	}
}

func TestArgs(t *testing.T) {
	j := job()
	j.End = 0
	if !slices.Contains(j.Args(), "*30:00-inf") {
		t.Errorf("open end: %q", j.Args())
	}
	j.Full = true
	if slices.Contains(j.Args(), "--download-sections") {
		t.Errorf("full video should not ask for a section: %q", j.Args())
	}
	j = job()
	j.Exact = true
	if !slices.Contains(j.Args(), "--force-keyframes-at-cuts") {
		t.Errorf("exact cut: %q", j.Args())
	}
	j.Start, j.End = 0, 3*time.Hour
	if j.IsClip() {
		t.Error("start to end is the whole video, not a clip")
	}
}

func TestFileName(t *testing.T) {
	j := job()
	if got, want := j.FileName(".mkv"), "Some_ Stream 30.00-2.00.00 1080p [id1].mkv"; got != want {
		t.Errorf("got %q; want %q", got, want)
	}
	j.Video.Title = strings.Repeat("น้ำ", 200)
	if got := j.FileName(".mkv"); len(got) > 245 || !strings.HasSuffix(got, "[id1].mkv") || !strings.HasPrefix(got, "น้ำ") {
		t.Errorf("long title: %d bytes, %q", len(got), got)
	}
	j.Video.Title = "../.."
	if got := j.FileName(".mkv"); strings.Contains(got, "/") || strings.HasPrefix(got, ".") {
		t.Errorf("unsafe name %q", got)
	}
}
