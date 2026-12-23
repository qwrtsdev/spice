package media

import (
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	for output, want := range map[string]string{
		"ERROR: [youtube] x: Sign in to confirm you’re not a bot.": "thinks you're a bot",
		"ERROR: [youtube] x: Sign in to confirm your age.":         "wants a login",
		"WARNING: a\nERROR: something new\x1b[0m\nbye":             "something new[0m",
		"": "stopped with an error",
	} {
		if got := Explain(output); !strings.Contains(got, want) {
			t.Errorf("Explain(%q) = %q; want %q", output, got, want)
		}
	}
}
