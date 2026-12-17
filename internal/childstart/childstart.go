// Package childstart starts a program Leafen runs beside itself — this same
// program started again to read a file's words or to run an app — with a
// pipe to its input and one from its output. It keeps to the standard
// library, as the file text package that every service reads files with
// does: that package starts its reader through it.
package childstart

import (
	"io"
	"os/exec"
)

// Start starts command with a pipe to its input and one from its output, as
// command.StdinPipe, command.StdoutPipe and command.Start do; command.Process
// and command.Wait work as after them. command's Stdin and Stdout are left
// unset for these pipes, and the caller closes the output once it is done
// reading (Wait may close it too). On Windows a window program — the desktop
// app's, started again — starts without the busy pointer Windows shows while
// a window program starts (start_windows.go); a console program, and any
// program elsewhere, starts as command.Start starts it.
func Start(command *exec.Cmd) (io.WriteCloser, io.ReadCloser, error) {
	if command.Err == nil {
		if input, output, started := startQuietly(command); started {
			return input, output, nil
		}
	}
	input, err := command.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	if err := command.Start(); err != nil {
		return nil, nil, err
	}
	return input, output, nil
}
