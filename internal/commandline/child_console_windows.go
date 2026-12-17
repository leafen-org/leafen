//go:build windows

package commandline

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

var procGetConsoleWindow = consoleKernel32.NewProc("GetConsoleWindow")

// NoConsoleWindow has a program Leafen starts — an app worker, cloudflared,
// Claude Code's command line, the server started anew — run without a window
// where this program has no console window to share. Windows gives a console
// program started by one with no console (the desktop app's window program,
// or the server's program started by a launcher that left it none) a console
// of its own and shows it: a Terminal window that flashes for a short helper
// and stays for a long one, which closing ends. The program still gets a
// console, only no window, so it runs as it would in one. Where this program
// has a console — a terminal, or one hidden from view — the program shares it
// as before, and the terminal's Ctrl+C and closing reach it too. A window
// program is started as before: Windows leaves the flag to console programs.
// The reader of a file's words starts the same way; internal/filetext keeps to
// the standard library and holds the same few lines.
func NoConsoleWindow(command *exec.Cmd) {
	if window, _, _ := procGetConsoleWindow.Call(); window != 0 {
		return
	}
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}
	command.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
