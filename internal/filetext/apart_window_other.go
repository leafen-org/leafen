//go:build !windows

package filetext

import "os/exec"

// readerWithoutWindow: a process started elsewhere opens no window of its own
// (apart_window_windows.go).
func readerWithoutWindow(*exec.Cmd) {}
