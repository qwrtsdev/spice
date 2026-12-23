// Package timecode turns text like "1:30:00" or "45m" into durations and back.
package timecode

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	errFormat = errors.New("write it like 1:30:00, 90 or 1h30m")

	plain = regexp.MustCompile(`^\d{1,7}(\.\d{1,3})?$`)
	clock = regexp.MustCompile(`^(?:(\d{1,4}):)?(\d{1,5}):(\d{1,2}(?:\.\d{1,3})?)$`)
	units = regexp.MustCompile(`^(?:(\d{1,4})h)?(?:(\d{1,5})m)?(?:(\d{1,7}(?:\.\d{1,3})?)s)?$`)
)

// Parse reads a time. A number alone is seconds.
func Parse(text string) (time.Duration, error) {
	text = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(text), " ", ""))
	if plain.MatchString(text) {
		return build("", "", text), nil
	}
	if m := clock.FindStringSubmatch(text); m != nil {
		if number(m[3]) >= 60 || (m[1] != "" && number(m[2]) >= 60) {
			return 0, errors.New("minutes and seconds stop at 59")
		}
		return build(m[1], m[2], m[3]), nil
	}
	if m := units.FindStringSubmatch(text); m != nil && text != "" {
		return build(m[1], m[2], m[3]), nil
	}
	return 0, errFormat
}

// Format writes a time as M:SS or H:MM:SS, with a fraction only if there is one.
func Format(d time.Duration) string {
	d = max(d, 0).Round(time.Millisecond)
	h, m, s := int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60
	out := fmt.Sprintf("%d:%02d", m, s)
	if h > 0 {
		out = fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	if ms := d.Milliseconds() % 1000; ms > 0 {
		out += strings.TrimRight(fmt.Sprintf(".%03d", ms), "0")
	}
	return out
}

func build(h, m, s string) time.Duration {
	seconds := number(h)*3600 + number(m)*60 + number(s)
	return time.Duration(seconds * float64(time.Second)).Round(time.Millisecond)
}

// number trusts the patterns above, so an empty group is simply zero.
func number(s string) float64 {
	n, _ := strconv.ParseFloat(s, 64)
	return n
}
