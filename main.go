// Spice downloads just the part of a video you want.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/qwrtsdev/spice/internal/ui"
)

// version is set when building a release.
var version = ""

const usage = `Spice downloads just the part of a video you want.

  spice                 open the form
  spice URL             open the form and read that link
  spice URL -- FLAGS    pass everything after -- straight to yt-dlp

  -s, --start TIME      where the clip starts, like 30:00
  -e, --end TIME        where the clip ends, like 2:00:00
  -q, --quality WHAT    best, audio, or a height like 720
  -d, --dir FOLDER      folder to save in (default: this one)
      --icons SET       auto, nerd, plain or ascii
      --no-motion       turn animations off
      --full-screen     use the whole terminal
      --setup           check and install the programs Spice needs
      --demo            look at every screen with made-up data
      --version         print the version
`

type mode int

const (
	modeForm mode = iota
	modeDemo
	modeVersion
)

func main() {
	opt, mode, err := parse(os.Args[1:])
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(usage)
		return
	case err != nil:
		fmt.Fprintf(os.Stderr, "spice: %v\nTry: spice --help\n", err)
		os.Exit(2)
	case mode == modeVersion:
		fmt.Println("spice " + buildVersion())
		return
	}
	if err := run(opt, mode); err != nil {
		fmt.Fprintln(os.Stderr, "spice:", err)
		os.Exit(1)
	}
}

func run(opt ui.Options, mode mode) error {
	var app interface {
		tea.Model
		Attach(*tea.Program)
		Close()
		Saved() string
	}
	if mode == modeDemo {
		app = ui.NewDemo(opt)
	} else {
		app = ui.New(opt)
	}
	defer app.Close()
	program := tea.NewProgram(app)
	app.Attach(program)

	// Closing the terminal window must stop the download and clean up too.
	closed := make(chan os.Signal, 1)
	signal.Notify(closed, syscall.SIGHUP, syscall.SIGTERM)
	go func() {
		<-closed
		program.Kill()
	}()
	_, err := program.Run()
	if errors.Is(err, tea.ErrProgramKilled) || errors.Is(err, tea.ErrInterrupted) {
		return nil
	}
	if path := app.Saved(); path != "" {
		fmt.Println("Saved", path)
	}
	return err
}

// parse accepts options before and after the link, which the flag package
// alone does not.
func parse(args []string) (ui.Options, mode, error) {
	var opt ui.Options
	if i := slices.Index(args, "--"); i >= 0 {
		opt.Extra = args[i+1:]
		args = args[:i]
	}
	var demo, showVersion bool
	flags := flag.NewFlagSet("spice", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	for name, target := range map[string]*string{"start": &opt.Start, "end": &opt.End, "quality": &opt.Quality, "dir": &opt.Dir} {
		flags.StringVar(target, name, "", "")
		flags.StringVar(target, name[:1], "", "")
	}
	flags.StringVar(&opt.Icons, "icons", "auto", "")
	flags.BoolVar(&opt.NoMotion, "no-motion", false, "")
	flags.BoolVar(&opt.FullScreen, "full-screen", false, "")
	flags.BoolVar(&opt.Setup, "setup", false, "")
	flags.BoolVar(&demo, "demo", false, "")
	flags.BoolVar(&showVersion, "version", false, "")

	for len(args) > 0 {
		if err := flags.Parse(args); err != nil {
			return opt, modeForm, err
		}
		if args = flags.Args(); len(args) > 0 {
			if opt.URL != "" {
				return opt, modeForm, fmt.Errorf("one link at a time, but got %q as well", args[0])
			}
			opt.URL, args = args[0], args[1:]
		}
	}
	if !slices.Contains(ui.IconNames, opt.Icons) {
		return opt, modeForm, fmt.Errorf("--icons must be one of %s", strings.Join(ui.IconNames, ", "))
	}
	if opt.Dir == "" {
		opt.Dir = "."
	}
	switch {
	case showVersion:
		return opt, modeVersion, nil
	case demo:
		return opt, modeDemo, nil
	}
	return opt, modeForm, nil
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "dev"
}
