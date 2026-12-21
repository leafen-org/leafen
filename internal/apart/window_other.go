//go:build !windows

package apart

import "os/exec"

// withoutWindow: a process started elsewhere opens no window of its own
// (window_windows.go).
func withoutWindow(*exec.Cmd) {}
