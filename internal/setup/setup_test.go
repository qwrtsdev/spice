package setup

import (
	"slices"
	"strings"
	"testing"
)

func TestSteps(t *testing.T) {
	all := []string{"yt-dlp", "ffmpeg", "deno"}
	for _, c := range []struct {
		system, has string
		root        bool
		missing     []string
		want        string
	}{
		{"linux", "dnf sudo", false, all, "sudo dnf install -y yt-dlp ffmpeg-free nodejs"},
		{"linux", "apt-get sudo", true, []string{"yt-dlp"}, "apt-get install -y yt-dlp"},
		{"linux", "apk doas", false, all, "doas apk add yt-dlp ffmpeg deno"},
		{"darwin", "brew", false, []string{"ffmpeg"}, "brew install ffmpeg"},
		{"windows", "scoop", false, all, "scoop install yt-dlp ffmpeg deno"},
		{"linux", "", false, all, ""},
		{"linux", "dnf sudo", false, nil, ""},
	} {
		has := func(name string) bool { return slices.Contains(strings.Fields(c.has), name) }
		var got []string
		for _, step := range steps(c.system, c.root, has, c.missing) {
			got = append(got, strings.Join(step, " "))
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s with %q: got %q; want %q", c.system, c.has, got, c.want)
		}
	}
	winget := steps("windows", false, func(n string) bool { return n == "winget" }, all)
	if len(winget) != 3 || winget[2][len(winget[2])-1] != "DenoLand.Deno" {
		t.Errorf("winget steps: %q", winget)
	}
}

func TestReady(t *testing.T) {
	s := Status{Tools: []Tool{{Name: "yt-dlp", Path: "/x"}, {Name: "deno", Optional: true}}}
	if !s.Ready() || !slices.Equal(s.Missing(), []string{"deno"}) {
		t.Errorf("a missing optional tool should not block: %+v", s)
	}
}
