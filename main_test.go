package main

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	opt, _, err := parse([]string{"-s", "30:00", "https://x.test", "--end", "1h", "--", "--cookies-from-browser", "firefox"})
	if err != nil || opt.URL != "https://x.test" || opt.Start != "30:00" || opt.End != "1h" ||
		!slices.Equal(opt.Extra, []string{"--cookies-from-browser", "firefox"}) {
		t.Errorf("got %+v, %v", opt, err)
	}
	if _, m, _ := parse([]string{"--demo"}); m != modeDemo {
		t.Error("--demo is ignored")
	}
	for _, bad := range [][]string{{"a", "b"}, {"--nope"}, {"--icons", "x"}} {
		if _, _, err := parse(bad); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}
