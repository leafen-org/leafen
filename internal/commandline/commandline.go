// Package commandline is what Leafen's two programs share as a terminal
// runs them: the server's (cmd/leafen, `leafen`) and the desktop app's
// (desktop/, `leafen-desktop`), which run the same commands
// (internal/app). Prepare sets a typed command's input and output up for
// the terminal it was typed in (console_windows.go; elsewhere a terminal
// gives the program its own), and Failed says what went wrong with it.
package commandline

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Failed writes what went wrong with a typed command as one line on
// standard error, in the command's own words, and is the exit code a
// command that failed ends with, 1. Both programs say it so: the server's
// program and the desktop program with --dir wrote it with the log's date
// and time before it ("2026/11/19 04:51:56 no account on this server has
// the name nobody"), while the desktop program on the app's own data wrote
// the words alone (2026-11-19). An agent reports the message as it is
// (docs/install.md). A command whose end another program said (Exited)
// ends with that program's exit code, saying nothing more.
func Failed(err error) int {
	var exited Exited
	if errors.As(err, &exited) {
		return int(exited)
	}
	fmt.Fprintln(os.Stderr, err)
	return 1
}

// Exited is a command that ended as a program it ran ended, which said
// why itself: a server on Windows started anew to finish a restore
// (internal/app server_restart_windows.go).
type Exited int

func (code Exited) Error() string { return fmt.Sprintf("exit status %d", int(code)) }

// speaksProtocol says whether a command line's standard streams carry a
// protocol another program reads, which takes them as they are: `mcp`'s
// JSON-RPC, in UTF-8 whatever the terminal (MCP.md). The app worker, the
// other one, is started by the app platform and runs before Prepare.
func speaksProtocol(args []string) bool {
	return Command(args) == "mcp"
}

// rootValueFlags are the program's own flags that take a value as the next
// argument (PocketBase's and the setup's, internal/app/app.go), so that a
// value isn't read as the command's name.
var rootValueFlags = []string{"--dir", "--encryptionEnv", "--queryTimeout", "--setup-open"}

// rootSwitch is the program's own flag that takes no value as the next
// argument (PocketBase's).
const rootSwitch = "--dev"

// Command is the command a command line names: its first argument that is
// neither a flag nor a flag's value; "" where it names none. The program's
// own flags may stand before it (`leafen --dir=… serve`), so a command is
// read by this, not as the line's first argument.
func Command(args []string) string {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			return arg
		}
		if slices.Contains(rootValueFlags, arg) {
			index++
		}
	}
	return ""
}

// Words are a command line without the program's own flags, wherever they
// stand in it, which the `app` commands are read from: they work on an
// app's folder and open no server's data, so `leafen --dir ./data app init
// notes` is `leafen app init notes` (read with the flag before it, the line
// was none of the app platform's, and wrote a page plugin, unasked,
// instead). A flag left without its value stays, for the command to refuse.
func Words(args []string) []string {
	words := []string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return append(words, args[index:]...)
		}
		name, _, valued := strings.Cut(arg, "=")
		if name == rootSwitch || valued && slices.Contains(rootValueFlags, name) {
			continue
		}
		if slices.Contains(rootValueFlags, arg) && index+1 < len(args) {
			index++
			continue
		}
		words = append(words, arg)
	}
	return words
}
