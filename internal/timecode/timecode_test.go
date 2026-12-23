package timecode

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	good := map[string]time.Duration{
		"90":      90 * time.Second,
		"30:00":   30 * time.Minute,
		"1:30:00": 90 * time.Minute,
		"130:00":  130 * time.Minute,
		"1h30m":   90 * time.Minute,
		" 2H ":    2 * time.Hour,
		"45m":     45 * time.Minute,
		"1:02.5":  62500 * time.Millisecond,
		"0":       0,
	}
	for text, want := range good {
		if got, err := Parse(text); err != nil || got != want {
			t.Errorf("Parse(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "abc", "1:75", "1:75:00", "-5", "1:2:3:4", "h", "99999999999"} {
		if got, err := Parse(text); err == nil {
			t.Errorf("Parse(%q) = %v; want an error", text, got)
		}
	}
}

func TestFormat(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0:                        "0:00",
		90 * time.Second:         "1:30",
		130 * time.Minute:        "2:10:00",
		62500 * time.Millisecond: "1:02.5",
	} {
		if got := Format(d); got != want {
			t.Errorf("Format(%v) = %q; want %q", d, got, want)
		}
	}
}
