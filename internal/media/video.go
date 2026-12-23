// Package media describes videos and turns a chosen clip into yt-dlp arguments.
package media

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Quality is one thing the user can pick. A zero Height means "no limit".
type Quality struct {
	Label  string
	Height int
	Audio  bool
	Bytes  int64 // estimate for the whole video, 0 when unknown
}

// Video is what yt-dlp knows about a link.
type Video struct {
	ID        string
	Title     string
	Channel   string
	URL       string
	Duration  time.Duration // 0 when unknown
	Live      bool
	Qualities []Quality // best first, audio last
}

type rawFormat struct {
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	VCodec     string  `json:"vcodec"`
	ACodec     string  `json:"acodec"`
	Size       float64 `json:"filesize"`
	SizeApprox float64 `json:"filesize_approx"`
	Bitrate    float64 `json:"tbr"` // kbit/s
}

type rawVideo struct {
	ID       string      `json:"id"`
	Title    string      `json:"title"`
	Channel  string      `json:"channel"`
	Uploader string      `json:"uploader"`
	Site     string      `json:"extractor_key"`
	Page     string      `json:"webpage_url"`
	Duration float64     `json:"duration"`
	Status   string      `json:"live_status"`
	Formats  []rawFormat `json:"formats"`
	Entries  []*rawVideo `json:"entries"`
}

// ParseVideo reads the output of "yt-dlp -J". Playlists give their first video.
func ParseVideo(data []byte, url string) (Video, error) {
	var raw rawVideo
	if err := json.Unmarshal(data, &raw); err != nil {
		return Video{}, fmt.Errorf("yt-dlp gave an unreadable answer: %w", err)
	}
	for raw.Entries != nil {
		i := slices.IndexFunc(raw.Entries, func(e *rawVideo) bool { return e != nil })
		if i < 0 {
			return Video{}, errors.New("that playlist has no videos")
		}
		raw = *raw.Entries[i]
		url = cmp.Or(raw.Page, url)
	}
	v := Video{
		ID:       raw.ID,
		Title:    cmp.Or(Clean(raw.Title), "Untitled video"),
		Channel:  Clean(cmp.Or(raw.Channel, raw.Uploader, raw.Site)),
		URL:      url,
		Duration: time.Duration(raw.Duration * float64(time.Second)).Round(time.Second),
		Live:     raw.Status == "is_live",
	}
	v.Qualities = qualities(raw.Formats, raw.Duration)
	return v, nil
}

// qualities relies on yt-dlp listing formats from worst to best.
func qualities(formats []rawFormat, seconds float64) []Quality {
	var audio int64
	hasAudio, hasVideo := len(formats) == 0, len(formats) == 0
	byLabel := map[string]Quality{}
	for _, f := range formats {
		size := f.bytes(seconds)
		if f.VCodec == "none" {
			if f.ACodec != "none" {
				hasAudio, audio = true, size
			}
			continue
		}
		hasVideo = true
		hasAudio = hasAudio || f.ACodec != "none"
		if f.Height == 0 {
			continue
		}
		// Upright videos are named by their short side, like on the site.
		short := f.Height
		if f.Width > 0 {
			short = min(f.Width, f.Height)
		}
		label := strconv.Itoa(short) + "p"
		height := max(f.Height, byLabel[label].Height)
		byLabel[label] = Quality{Label: label, Height: height, Bytes: size}
	}

	var out []Quality
	for _, q := range byLabel {
		if q.Bytes > 0 {
			q.Bytes += audio
		}
		out = append(out, q)
	}
	slices.SortFunc(out, func(a, b Quality) int { return b.Height - a.Height })
	if len(out) == 0 && hasVideo {
		out = append(out, Quality{Label: "Best"})
	}
	if len(out) > 0 {
		out[0].Height = 0 // the best one needs no limit
	}
	if hasAudio {
		out = append(out, Quality{Label: "Audio only", Audio: true, Bytes: audio})
	}
	return out
}

func (f rawFormat) bytes(seconds float64) int64 {
	return int64(cmp.Or(f.Size, f.SizeApprox, f.Bitrate*1000/8*seconds))
}

// Pick finds the quality for "best", "audio" or a height. A height that does
// not exist gives the next one down.
func (v Video) Pick(want string) int {
	want = strings.ToLower(strings.TrimSpace(want))
	last := len(v.Qualities) - 1
	if strings.HasPrefix(want, "audio") {
		return max(last, 0)
	}
	height := number(want)
	if height == 0 {
		return 0
	}
	lowest := 0
	for i, q := range v.Qualities {
		if q.Audio {
			break
		}
		if n := number(q.Label); n > 0 && n <= height {
			return i
		}
		lowest = i
	}
	return lowest
}

func number(label string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(label, "p"))
	return n
}

// Clean drops control characters, so text from a website can't drive the terminal.
func Clean(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return ' '
		case unicode.IsControl(r), r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069:
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}
