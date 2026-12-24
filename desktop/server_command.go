//go:build !ios && !android

package main

import (
	"os"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/commandline"
	"leafen.org/leafen/internal/platformmount"
	"leafen.org/leafen/internal/servicemount"
)

// Leafen is one program: the
// desktop app's window, and without a window a server's command line —
// `leafen serve --http=… --dir=…` and its other commands. The Docker image,
// and Linux, carry the same server without the window (cmd/leafen).

// runServerCommand runs a server's command line, without a window, and
// says how it ended; false when the line opens the app (opensApp). Every
// command works on the data folder --dir names, else on the app's own data
// (account_command.go): one rule for all of them (2026-11-19: `connect` and
// `backup` looked for ./data in the folder they were typed in, while
// `setup` and `account` found the app's).
func runServerCommand(args []string) (int, bool) {
	// The services beside the pages — the messenger, the drive and its
	// office, the platform's installed apps — stand in the app's own server
	// and in a command line's alike, as in the server alone
	// (internal/servicemount): they are mounted before either makes its
	// server.
	servicemount.Mount()
	if opensApp(args) {
		// The app's own server names this program too in what it tells an
		// agent to run (the MCP instructions, setup status's next step), as
		// a terminal in any folder of this computer types it.
		app.UseDesktopProgram(typedProgramAnywhere())
		return 0, false
	}
	// Typed in a terminal, it writes there, as the server's program does
	// (internal/commandline).
	finish := commandline.Prepare(args)
	defer finish()
	// What the commands print names this program as it is typed (`connect`'s
	// `mcp call` too, the app commands' next steps), on whichever data they
	// work; a server it serves names it as a terminal in any folder types
	// it, as the app's own server does.
	if commandline.Command(args) == "serve" {
		app.UseDesktopProgram(typedProgramAnywhere())
	} else {
		app.UseDesktopProgram(typedProgram())
	}
	// The app platform's commands first (internal/platformmount); the page plugins' take the rest of app.
	// What they print to run next names this program as typed, as the page plugins' commands do. Both read
	// the line without the program's own flags (commandline.Words).
	words := commandline.Words(args)
	program := platformmount.Program{Command: app.TypedCommand, Word: app.TypedWord, VersionChange: app.VersionChange, StartServer: app.StartTryServer}
	if code, ran := platformmount.RunCommand(program, words, os.Stdout, os.Stderr); ran {
		return code, true
	}
	if len(words) > 0 && words[0] == "app" {
		return app.RunAppCommand(desktopProgram, words[1:]), true
	}
	if !dirGiven(args) {
		return runOwnDataCommand(args), true
	}
	// Its folder without --dir is the app's own data, as for a command
	// without one: a command naming another folder prints its next ones with
	// that --dir (one leaving it out works on the app's data), and one naming
	// the app's own, without.
	own, err := localDataPath()
	if err != nil {
		own = "data"
	}
	product := app.NewWithDataDir(own)
	describeProgram(product)
	if err := app.Execute(product); err != nil {
		return commandline.Failed(err), true
	}
	return 0, true
}

// opensApp says whether a line the program starts with opens the app: none
// at all; a start behind the window, at login or after an update
// (--background); the updater's helper (apply-update, main.go); or a link the
// system hands the app to open, as Windows starts it for a leafen: link
// (links_desktop.go). Any other line is the command line's, a word it doesn't
// know included, which it says and ends, opening no window and no data
// (2026-12-06: a mistyped `restor --dir …` started the app, whose own server
// read the line's --dir and made a new data folder there).
func opensApp(args []string) bool {
	return len(args) == 0 || args[0] == "apply-update" || strings.Contains(args[0], "://") || slices.Contains(args, "--background")
}

// describeProgram says in the program's help (`leafen-desktop help`) what it
// does without a command, and on which data its commands work, naming the
// program as it is typed (on Windows without .exe, docs/install.md).
func describeProgram(product *pocketbase.PocketBase) {
	product.RootCmd.Use = desktopProgram
	product.RootCmd.Long = "Leafen. Without a command it opens the Leafen app. With one it runs that command without a window, on the app's " +
		"own data unless --dir names another data folder: `serve` runs a server, and the others set it up, back it up, restore it " +
		"and connect agents to it."
}
