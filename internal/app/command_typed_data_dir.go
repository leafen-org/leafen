package app

import (
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"github.com/spf13/cobra"

	"leafen.org/leafen/internal/commandline"
)

// typedDataDir is the data folder a command line's --dir names, as an
// absolute path, where it isn't the one the program works on without --dir:
// every command it prints for the agent to run next carries it
// (leafenTypedProgram), as one run without it works on other data
// (2026-12-06: the desktop app's program run with --dir gave setup start's
// confirmation without it, which set up the app's own data instead). ""
// where --dir names nothing else, and for the server's own program serving,
// whose texts reach agents on other computers, where its folder names
// nothing; the desktop app's program serving a folder carries it, as its
// texts go to agents on this computer.
var typedDataDir string

// noteTypedDataDir keeps the folder the command line's --dir names, as the
// command found there runs. The app commands work on an app's folder,
// wherever --dir stands, so what they print carries none.
func noteTypedDataDir(pb *pocketbase.PocketBase, command *cobra.Command) {
	typedDataDir = ""
	flag := pb.RootCmd.PersistentFlags().Lookup("dir")
	if flag == nil || !flag.Changed || command == nil || commandUnder(command, "app") ||
		command.Name() == "serve" && typedDesktopProgram == "" {
		return
	}
	dir, err := filepath.Abs(pb.DataDir())
	if err != nil {
		return
	}
	if own, err := filepath.Abs(flag.DefValue); err == nil && own == dir {
		return
	}
	typedDataDir = dir
}

// commandUnder says whether a command is the root's command named name, or one of its own.
func commandUnder(command *cobra.Command, name string) bool {
	for ; command != nil && command.HasParent(); command = command.Parent() {
		if !command.Parent().HasParent() {
			return command.Name() == name
		}
	}
	return false
}

// typedDirWord is a folder as a terminal here takes it in a command line:
// as it is where every character reads as itself, else quoted — single
// quotes in a POSIX shell, PowerShell's on Windows.
func typedDirWord(dir string) string {
	if runtime.GOOS == "windows" {
		if commandline.PowerShellPlainPath(dir) {
			return dir
		}
		return psQuoted(dir)
	}
	plain := dir != "" && strings.IndexFunc(dir, func(char rune) bool {
		return !unicode.IsLetter(char) && !unicode.IsDigit(char) && !strings.ContainsRune("/._-+:,@%=", char)
	}) < 0
	if plain {
		return dir
	}
	return shellQuoted(dir)
}
