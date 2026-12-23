package media

import (
	"cmp"
	"fmt"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/qwrtsdev/spice/internal/timecode"
)

// Prefer is the yt-dlp sort order: resolution first, then frame rate, then HDR,
// and m3u8 streams only as a tie-break because clips from them are faster.
const Prefer = "res,fps,hdr:12,proto:m3u8"

// Job is one download.
type Job struct {
	Video   Video
	Quality Quality
	Start   time.Duration
	End     time.Duration // 0 means the end of the video
	Exact   bool
	Full    bool // fetch the whole video, then cut it locally
	Dir     string
	Extra   []string // passed straight to yt-dlp
}

// IsClip reports whether only part of the video is wanted.
func (j Job) IsClip() bool {
	return j.Start > 0 || (j.End > 0 && j.End != j.Video.Duration)
}

// Length is how long the result should be, or 0 when that can't be known.
func (j Job) Length() time.Duration {
	return max(cmp.Or(j.End, j.Video.Duration)-j.Start, 0)
}

// Bytes estimates the size of the result, or 0 when that can't be known.
func (j Job) Bytes() int64 {
	if j.Video.Duration == 0 {
		return 0
	}
	return int64(float64(j.Quality.Bytes) * j.Length().Seconds() / j.Video.Duration.Seconds())
}

// Args are the yt-dlp arguments that matter to a person. Paths and progress
// flags are added by the downloader.
func (j Job) Args() []string {
	var args []string
	if j.Quality.Audio {
		args = append(args, "-f", "ba/b", "-x")
	} else {
		format := "bv*+ba/b"
		if h := j.Quality.Height; h > 0 {
			format = fmt.Sprintf("bv*[height<=%d]+ba/b[height<=%d]", h, h)
		}
		args = append(args, "-f", format, "--merge-output-format", "mkv", "-S", Prefer)
	}
	if j.IsClip() && !j.Full {
		end := "inf"
		if j.End > 0 {
			end = timecode.Format(j.End)
		}
		args = append(args, "--download-sections", "*"+timecode.Format(j.Start)+"-"+end)
		if j.Exact && !j.Quality.Audio {
			args = append(args, "--force-keyframes-at-cuts",
				"--downloader-args", "ffmpeg_o:"+strings.Join(ExactCodec, " "))
		}
	}
	return append(args, j.Extra...)
}

// ExactCodec is how exact cuts are encoded.
var ExactCodec = []string{"-c:v", "libx264", "-crf", "18", "-c:a", "copy"}

// Command is the yt-dlp command as someone would type it.
func (j Job) Command() string {
	words := append([]string{"yt-dlp"}, j.Args()...)
	words = append(words, j.Video.URL)
	for i, w := range words {
		words[i] = quote(w, runtime.GOOS == "windows")
	}
	return strings.Join(words, " ")
}

func quote(word string, windows bool) string {
	safe := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:,+=@", r)
	}
	switch {
	case word != "" && strings.IndexFunc(word, func(r rune) bool { return !safe(r) }) < 0:
		return word
	case windows:
		return `"` + strings.ReplaceAll(word, `"`, `\"`) + `"`
	case !strings.ContainsAny(word, "\"$`\\!"):
		return `"` + word + `"`
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// FileName is the final name, such as "Title 30.00-2.00.00 1080p [id].mkv".
func (j Job) FileName(ext string) string {
	parts := []string{}
	if j.IsClip() {
		end := "end"
		if e := cmp.Or(j.End, j.Video.Duration); e > 0 {
			end = timecode.Format(e)
		}
		parts = append(parts, strings.ReplaceAll(timecode.Format(j.Start)+"-"+end, ":", "."))
	}
	if j.Quality.Audio {
		parts = append(parts, "audio")
	} else {
		parts = append(parts, strings.ToLower(j.Quality.Label))
		if j.Exact && j.IsClip() {
			parts = append(parts, "exact")
		}
	}
	if j.Video.ID != "" {
		parts = append(parts, "["+shorten(safeName(j.Video.ID), 60)+"]")
	}
	tail := " " + strings.Join(parts, " ") + ext
	// Most file systems stop at 255 bytes; leave room for a " (2)".
	title := strings.TrimLeft(shorten(safeName(j.Video.Title), 240-len(tail)), ".- ")
	return cmp.Or(title, "video") + tail
}

func safeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, Clean(s))
	return strings.Join(strings.Fields(s), " ")
}

func shorten(s string, bytes int) string {
	if len(s) <= bytes {
		return s
	}
	for bytes > 0 && !utf8.RuneStart(s[bytes]) {
		bytes--
	}
	return strings.TrimSpace(s[:bytes])
}
