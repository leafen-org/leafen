package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"leafen.org/leafen/internal/commandline"
)

// typedProgram is the app's program as the commands it prints are typed to
// run it again: on Windows `.\leafen-desktop` in its own folder, which
// PowerShell needs (it runs nothing from the folder it is in by its bare
// name, 2026-11-19) and cmd takes, and which runs the console program beside
// it (console/main.go); elsewhere the program's full path, as on a Mac,
// where no folder a terminal looks in holds it. On Windows a path with
// anything PowerShell reads as its own syntax goes single-quoted after "&"
// (commandline.PowerShellPlainPath, commandline.PowerShellQuoted). The
// Microsoft Store's app is typed by its alias, its name alone, from any
// folder: Windows runs no program inside a package by its path.
func typedProgram() string {
	if program, err := os.Executable(); err == nil && runtime.GOOS == "windows" && !packagedApp() {
		if here, err := os.Getwd(); err == nil && strings.EqualFold(filepath.Clean(here), filepath.Dir(program)) {
			return `.\` + desktopProgram
		}
	}
	return typedProgramAnywhere()
}

// typedProgramAnywhere is the app's program as a terminal in any folder
// types it: what the app's own server tells an agent on this computer, whose
// terminal is in a folder of its own (2026-12-06: the window's server gave
// agents `leafen connect` and `leafen mcp secret`, which no terminal on a
// Mac or Windows finds) — typedProgram without its own folder's shortcut.
func typedProgramAnywhere() string {
	program, err := os.Executable()
	if err != nil || runtime.GOOS == "windows" && packagedApp() {
		return desktopProgram
	}
	if runtime.GOOS == "windows" {
		program = strings.TrimSuffix(program, filepath.Ext(program))
		if commandline.PowerShellPlainPath(program) {
			return program
		}
		return "& " + commandline.PowerShellQuoted(program)
	}
	program = typedByName(program)
	if strings.ContainsAny(program, " '\"&;()") {
		return "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
	}
	return program
}
