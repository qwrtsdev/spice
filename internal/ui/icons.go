package ui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// icons is one complete set of symbols. Each is one cell wide.
type icons struct {
	name                 string
	mark                 string // the field you're in
	left, right          string // around a choice
	ok, fail, warn       string
	clock, person        string
	track, fill, waiting string // the ruler: outside, done, still to do
	open, close          string // the ends of the clip
}

var iconSets = map[string]icons{
	"nerd": {name: "nerd", mark: "›", left: "‹", right: "›",
		ok: "\uf00c", fail: "\uf00d", warn: "\uf071", clock: "\uf017", person: "\uf007",
		track: "─", fill: "━", waiting: "╌", open: "[", close: "]"},
	"plain": {name: "plain", mark: "›", left: "‹", right: "›",
		ok: "✓", fail: "✗", warn: "!", clock: " ", person: " ",
		track: "─", fill: "━", waiting: "╌", open: "[", close: "]"},
	"ascii": {name: "ascii", mark: ">", left: "<", right: ">",
		ok: "+", fail: "x", warn: "!", clock: " ", person: " ",
		track: "-", fill: "=", waiting: ".", open: "[", close: "]"},
}

// IconNames are the values --icons accepts.
var IconNames = []string{"auto", "nerd", "plain", "ascii"}

func pickIcons(want string) icons {
	if set, ok := iconSets[want]; ok {
		return set
	}
	switch {
	case !utf8Terminal():
		return iconSets["ascii"]
	case hasNerdFont():
		return iconSets["nerd"]
	}
	return iconSets["plain"]
}

func utf8Terminal() bool {
	if runtime.GOOS == "windows" {
		return true // Bubble Tea switches the console to UTF-8
	}
	for _, name := range []string{"LC_ALL", "LC_CTYPE", "LANG"} {
		if v := strings.ToLower(os.Getenv(name)); v != "" {
			return strings.Contains(v, "utf-8") || strings.Contains(v, "utf8")
		}
	}
	return runtime.GOOS == "darwin"
}

func hasNerdFont() bool {
	home, _ := os.UserHomeDir()
	var dir string
	switch runtime.GOOS {
	case "windows":
		dir = filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts")
	case "darwin":
		dir = filepath.Join(home, "Library", "Fonts")
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		out, _ := exec.CommandContext(ctx, "fc-list", ":", "family").Output()
		return strings.Contains(string(out), "Nerd Font")
	}
	found, _ := filepath.Glob(filepath.Join(dir, "*Nerd*"))
	return len(found) > 0
}
