//go:build !windows

package commandline

import "os/exec"

// NoConsoleWindow: a program started elsewhere opens no window of its own
// (child_console_windows.go).
func NoConsoleWindow(*exec.Cmd) {}
