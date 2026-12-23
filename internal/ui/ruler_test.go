package ui

import (
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func testRuler() ruler {
	return ruler{icons: iconSets["ascii"], width: 41, mode: rulerReady, duration: 400 * time.Second,
		start: 100 * time.Second, end: 300 * time.Second}
}

func TestRulerPictures(t *testing.T) {
	r := testRuler()
	check := func(name, wantLabels, wantLine string) {
		t.Helper()
		if got := ansi.Strip(r.labels()); got != wantLabels {
			t.Errorf("%s labels\n got %q\nwant %q", name, got, wantLabels)
		}
		if got := ansi.Strip(r.line()); got != wantLine {
			t.Errorf("%s line\n got %q\nwant %q", name, got, wantLine)
		}
	}
	check("ready", "0:00      1:40             5:00      6:40", "----------[===================]----------")
	r.mode, r.fraction = rulerWorking, 0.5
	check("half", "0:00      1:40             5:00      6:40", "----------[==========.........]----------")
	r.mode = rulerSaved
	check("saved", "          1:40             5:00", "          [===================]          ")
	r = testRuler()
	r.start, r.end = 0, 0
	check("everything", "0:00                                 6:40", "[=======================================]")
	r.start, r.end = 399*time.Second, 400*time.Second
	check("tiny", "0:00                          6:39 - 6:40", "---------------------------------------[]")
	r = ruler{icons: iconSets["ascii"], width: 10}
	check("empty", "", "----------")
}

func TestRulerNeverChangesWidth(t *testing.T) {
	for mode := rulerEmpty; mode <= rulerFailed; mode++ {
		for age := time.Duration(0); age < 3*time.Second; age += 70 * time.Millisecond {
			r := testRuler()
			r.mode, r.age, r.motion, r.fraction = mode, age, true, age.Seconds()/3
			if w := ansi.StringWidth(r.line()); w != r.width {
				t.Fatalf("mode %d at %v is %d wide", mode, age, w)
			}
		}
	}
}

func TestDragTimes(t *testing.T) {
	r := testRuler()
	for x, want := range map[int]time.Duration{-3: 0, 0: 0, 10: 100 * time.Second, 40: 400 * time.Second, 99: 400 * time.Second} {
		if got := r.timeAt(x); got != want {
			t.Errorf("timeAt(%d) = %v; want %v", x, got, want)
		}
	}
}
