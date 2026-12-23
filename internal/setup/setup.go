// Package setup finds the programs Spice needs and knows how to install them.
package setup

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/qwrtsdev/spice/internal/download"
)

// Tool is one program Spice depends on.
type Tool struct {
	Name     string
	Why      string
	Path     string // empty when missing
	Optional bool
}

// Status is what is installed right now.
type Status struct {
	Tools []Tool
	Use   download.Tools
}

// runtimes can solve YouTube's JavaScript, best first. yt-dlp only looks for
// deno by itself; the others have to be named.
var runtimes = []struct{ program, name string }{
	{"deno", ""}, {"node", "node"}, {"bun", "bun"}, {"qjs", "quickjs"},
}

// Check looks for every tool on PATH.
func Check() Status {
	refreshPath()
	find := func(name string) string { path, _ := exec.LookPath(name); return path }
	use := download.Tools{YtDlp: find("yt-dlp"), FFmpeg: find("ffmpeg"), FFprobe: find("ffprobe")}
	ffmpeg := use.FFmpeg
	if use.FFprobe == "" {
		ffmpeg = "" // they come in one package, so half of it counts as missing
	}
	js := Tool{Name: "deno", Why: "reads YouTube pages", Optional: true}
	for _, r := range runtimes {
		if path := find(r.program); path != "" {
			js.Name, js.Path, use.Runtime = r.program, path, r.name
			break
		}
	}
	return Status{Use: use, Tools: []Tool{
		{Name: "yt-dlp", Why: "downloads videos", Path: use.YtDlp},
		{Name: "ffmpeg", Why: "cuts and joins", Path: ffmpeg},
		js,
	}}
}

// Ready reports whether Spice can work. A JavaScript runtime is only advised.
func (s Status) Ready() bool {
	return !slices.ContainsFunc(s.Tools, func(t Tool) bool { return t.Path == "" && !t.Optional })
}

// Missing names the tools that were not found.
func (s Status) Missing() []string {
	var out []string
	for _, t := range s.Tools {
		if t.Path == "" {
			out = append(out, t.Name)
		}
	}
	return out
}

// HasX264 reports whether this ffmpeg can make exact cuts.
func HasX264(ffmpeg string) bool {
	out, err := exec.Command(ffmpeg, "-hide_banner", "-encoders").Output()
	return err == nil && strings.Contains(string(out), " libx264 ")
}

type manager struct {
	program string
	install []string            // command before the package names
	names   map[string][]string // package names, when they differ from the tool
	single  bool                // takes one package at a time
	root    bool
}

// managers are tried in order for each system.
var managers = map[string][]manager{
	"linux": {
		{program: "dnf", install: []string{"dnf", "install", "-y"}, root: true,
			names: map[string][]string{"ffmpeg": {"ffmpeg-free"}, "deno": {"nodejs"}}},
		{program: "apt-get", install: []string{"apt-get", "install", "-y"}, root: true,
			names: map[string][]string{"deno": {"nodejs"}}},
		{program: "pacman", install: []string{"pacman", "-S", "--needed", "--noconfirm"}, root: true,
			names: map[string][]string{"deno": {"deno", "yt-dlp-ejs"}}},
		{program: "zypper", install: []string{"zypper", "--non-interactive", "install"}, root: true,
			names: map[string][]string{"deno": {"nodejs-default"}}},
		{program: "apk", install: []string{"apk", "add"}, root: true},
		{program: "brew", install: []string{"brew", "install"}},
	},
	"darwin": {
		{program: "brew", install: []string{"brew", "install"}},
	},
	"windows": {
		{program: "winget", single: true,
			install: []string{"winget", "install", "--accept-source-agreements", "--accept-package-agreements", "--exact", "--id"},
			names:   map[string][]string{"yt-dlp": {"yt-dlp.yt-dlp"}, "ffmpeg": {"yt-dlp.FFmpeg"}, "deno": {"DenoLand.Deno"}}},
		{program: "scoop", install: []string{"scoop", "install"}},
	},
}

// Steps are the commands that install the missing tools here. It is empty when
// no known package manager was found.
func Steps(missing []string) [][]string {
	has := func(name string) bool { _, err := exec.LookPath(name); return err == nil }
	return steps(runtime.GOOS, os.Geteuid() == 0, has, missing)
}

func steps(system string, isRoot bool, has func(string) bool, missing []string) [][]string {
	i := slices.IndexFunc(managers[system], func(m manager) bool { return has(m.program) })
	if i < 0 || len(missing) == 0 {
		return nil
	}
	m := managers[system][i]
	command := slices.Clone(m.install)
	if m.root && !isRoot {
		sudo := "sudo"
		if !has("sudo") && has("doas") {
			sudo = "doas"
		}
		command = append([]string{sudo}, command...)
	}
	var packages []string
	for _, tool := range missing {
		if names, ok := m.names[tool]; ok {
			packages = append(packages, names...)
		} else {
			packages = append(packages, tool)
		}
	}
	if !m.single {
		return [][]string{append(command, packages...)}
	}
	var out [][]string
	for _, p := range packages {
		out = append(out, append(slices.Clone(command), p))
	}
	return out
}

// refreshPath adds folders that installers use but a running program can't see
// until the terminal is opened again.
func refreshPath() {
	var extra []string
	switch runtime.GOOS {
	case "windows":
		extra = []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links")}
	case "darwin":
		extra = []string{"/opt/homebrew/bin", "/usr/local/bin"}
	}
	path := os.Getenv("PATH")
	for _, dir := range extra {
		if !slices.Contains(filepath.SplitList(path), dir) {
			path += string(os.PathListSeparator) + dir
		}
	}
	_ = os.Setenv("PATH", path)
}
