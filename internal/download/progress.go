package download

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/qwrtsdev/spice/internal/media"
	"github.com/qwrtsdev/spice/internal/timecode"
)

// Phase is what a download is busy with.
type Phase int

const (
	Starting Phase = iota
	Downloading
	Joining
	Cutting
	Checking
)

// Update is one progress report.
type Update struct {
	Phase    Phase
	Fraction float64       // 0 to 1, or -1 when the total is unknown
	At       time.Duration // how much of the clip is done, for clips and cuts
	Bytes    int64
}

const marker = "[spice]"

// progressFlags make yt-dlp print lines that reader understands.
var progressFlags = []string{"--newline", "--no-colors", "--progress-template",
	"download:" + marker + " %(info.format_id)s %(progress.downloaded_bytes)s " +
		"%(progress.total_bytes)s %(progress.total_bytes_estimate)s"}

var (
	ffmpegTime = regexp.MustCompile(`\btime=(\d+:\d\d:\d\d(?:\.\d{1,3})?)`)
	ffmpegSize = regexp.MustCompile(`\bsize=\s*(\d+)\s*(?:KiB|kB)`)
)

// reader turns program output into updates. Progress never goes backwards.
type reader struct {
	job    media.Job
	last   Update
	have   map[string]float64
	totals map[string]float64
	send   func(Update)
	log    func(string)
}

func newReader(job media.Job, send func(Update), log func(string)) *reader {
	return &reader{job: job, send: send, log: log, have: map[string]float64{}, totals: map[string]float64{}}
}

func (r *reader) phase(p Phase) {
	r.last = Update{Phase: p, Fraction: -1}
	r.send(r.last)
}

func (r *reader) line(s string) {
	if rest, ok := strings.CutPrefix(s, marker); ok {
		r.bytes(strings.Fields(rest))
		return
	}
	if m := ffmpegTime.FindStringSubmatch(s); m != nil {
		at, err := timecode.Parse(m[1])
		if err == nil {
			r.time(at, ffmpegSize.FindStringSubmatch(s))
		}
		return
	}
	if strings.HasPrefix(s, "frame=") || strings.HasPrefix(s, "size=") {
		return // ffmpeg has not started counting yet
	}
	if strings.HasPrefix(s, "[Merger]") || strings.HasPrefix(s, "[ExtractAudio]") {
		r.phase(Joining)
	}
	r.log(media.Clean(s))
}

func (r *reader) time(at time.Duration, size []string) {
	u := Update{Phase: max(r.last.Phase, Downloading), Fraction: -1, At: at}
	if total := r.job.Length(); total > 0 {
		u.Fraction = min(at.Seconds()/total.Seconds(), 1)
	}
	if size != nil {
		kb, _ := strconv.ParseInt(size[1], 10, 64)
		u.Bytes = kb * 1024
	}
	r.advance(u)
}

func (r *reader) bytes(f []string) {
	if len(f) != 4 {
		return
	}
	num := func(s string) float64 { n, _ := strconv.ParseFloat(s, 64); return n } // "NA" is 0
	r.have[f[0]] = num(f[1])
	r.totals[f[0]] = cmp.Or(num(f[2]), num(f[3]))
	var have, total float64
	for id := range r.have {
		have += r.have[id]
		total += r.totals[id]
	}
	// Video comes first and audio follows, so the estimate covers what is still unseen.
	total = max(total, float64(r.job.Quality.Bytes))
	u := Update{Phase: Downloading, Fraction: -1, Bytes: int64(have)}
	if total > 0 {
		u.Fraction = min(have/total, 1)
	}
	r.advance(u)
}

func (r *reader) advance(u Update) {
	if u.Phase == r.last.Phase {
		u.Fraction = max(u.Fraction, r.last.Fraction)
		u.At = max(u.At, r.last.At)
	}
	r.last = u
	r.send(u)
}
