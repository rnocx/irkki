package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/rnocx/irkki/internal/core"
	"github.com/rnocx/irkki/internal/tui"
	"github.com/rnocx/irkki/internal/tunnel"
	"github.com/rnocx/irkki/internal/upgrade"
	v "github.com/rnocx/irkki/internal/version"
	"golang.org/x/term"
)

// The Windows executable icon is a resource linked from rsrc_windows_amd64.syso,
// made from packaging/irkki.ico. Regenerate it after changing the icon with
// go generate ./cmd/irkki and commit the result.
//
//go:generate go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64 --icon ../../packaging/irkki.ico --manifest cli --product-name Irkki --file-description "Irkki IRC client" --original-filename irkki.exe --out rsrc

// version is set at release time with -ldflags "-X main.version=...". The
// internal/version package also takes -X for its own Version and BuildDate.
var version = "dev"

func main() {
	if version != "dev" && v.Version == "dev" {
		v.Version = version
	}
	if tunnel.Askpass() {
		return
	}
	fs := flag.NewFlagSet("irkki", flag.ExitOnError)
	// Read first, so that no child process is handed any of it.
	resume, resumeErr := upgrade.Inherited()
	upgrade.Remember()
	canUpgrade := fs.Bool(upgrade.CheckFlag, false, "say whether this program can take over a running Irkki")
	useTUI := fs.Bool("tui", false, "start the terminal interface (default in a terminal)")
	useGUI := fs.Bool("gui", false, "start the desktop interface")
	showVersion := fs.Bool("version", false, "print the version and exit")
	fs.BoolVar(showVersion, "v", false, "print the version and exit")
	fs.Parse(os.Args[1:])
	if *canUpgrade {
		fmt.Print(upgrade.Answer(v.Get().Release))
		return
	}
	if resumeErr != nil {
		fmt.Fprintln(os.Stderr, "irkki:", resumeErr)
	}
	if *showVersion {
		fmt.Println(v.Get())
		return
	}
	if *useTUI && *useGUI {
		fmt.Fprintln(os.Stderr, "irkki: --tui and --gui are mutually exclusive")
		os.Exit(2)
	}
	run := tui.Run
	env := launchEnvironment{
		desktopBuilt: desktopAvailable,
		terminal:     term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())),
		fromDesktop:  launchedFromDesktop(),
	}
	if shouldUseGUI(*useTUI, *useGUI, env) {
		run = runGUI
	}
	// The program that handed over was running in this terminal.
	if resume != nil {
		tui.Resume, run = resume, tui.Run
	}
	err := run()
	core.CloseHistory()
	var restart *upgrade.Request
	if errors.As(err, &restart) {
		err = restart.Exec(os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
