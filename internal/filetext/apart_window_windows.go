//go:build windows

package filetext

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CreateProcess's CREATE_NO_WINDOW.
const createNoWindow = 0x08000000

var procGetConsoleWindow = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")

// readerWithoutWindow starts the reading process without a window where this
// program has no console window to share, as the server starts its other
// programs (internal/commandline NoConsoleWindow): a console program started
// by one with no console — the desktop app's window program, or the server's
// started by a launcher that left it none — gets a console of its own, which
// Windows shows as a Terminal window for every file read. The process still
// has a console, only no window. Where this program has a console it shares
// it as before; the desktop app's program, a window program, is started as
// before.
func readerWithoutWindow(command *exec.Cmd) {
	if window, _, _ := procGetConsoleWindow.Call(); window != 0 {
		return
	}
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}
	command.SysProcAttr.CreationFlags |= createNoWindow
}
