//go:build !windows

package childstart

import (
	"io"
	"os/exec"
)

// startQuietly: only Windows gives a starting program a busy pointer
// (start_windows.go); elsewhere a program starts as exec starts it.
func startQuietly(*exec.Cmd) (io.WriteCloser, io.ReadCloser, bool) {
	return nil, nil, false
}
