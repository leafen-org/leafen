//go:build windows

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"sync/atomic"
	"syscall"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/sys/windows"

	"leafen.org/leafen/internal/commandline"
)

// Windows can't replace a process with its program started anew, as
// PocketBase's Restart does elsewhere, and Restart refuses there. So the
// server starts its program anew beside it, once it has let go of its
// addresses and data; the new one has the input, output and environment
// this one started with, and this one waits for it and ends as it ends
// (waitRestartedServer): a terminal, the console program beside the
// desktop app's (desktop/console), or a scheduled task that started the
// server still waits on it and takes its exit code.

// startStreams are the standard streams the program started with, before
// the command line put the console's in their place (commandline.Prepare):
// the program started anew takes those, and puts its own in place.
var startStreams = [3]*os.File{os.Stdin, os.Stdout, os.Stderr}

// restartedServer is the server's program started anew, once it is.
var restartedServer atomic.Pointer[exec.Cmd]

// restartProcess starts the server's program anew on the same command line.
func restartProcess(app core.App) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	event := &core.TerminateEvent{IsRestart: true}
	event.App = app
	return app.OnTerminate().Trigger(event, func(event *core.TerminateEvent) error {
		_ = event.App.ClearBootstrap()
		releaseServerDataLock()
		// A stop that came meanwhile ends the program instead (serverRestartGoesOn).
		if !serverRestartGoesOn(event) {
			return nil
		}
		next := exec.Command(program, os.Args[1:]...)
		next.Stdin, next.Stdout, next.Stderr = startStream(0), startStream(1), startStream(2)
		next.Env = os.Environ()
		commandline.NoConsoleWindow(next)
		if err := next.Start(); err != nil {
			// Said where the server's output goes too: its log closed with
			// its data. As Restart where the program doesn't start again,
			// the data opens here again, its lock taken again with it.
			if stderr := startStream(2); stderr != nil {
				fmt.Fprintf(stderr, "Leafen couldn't restart itself to finish a restore or a takeover: %v. Start it again.\n", err)
			}
			if openErr := event.App.Bootstrap(); openErr != nil {
				event.App.Logger().Error("the server couldn't open its data again", "error", openErr)
			}
			return err
		}
		restartedServer.Store(next)
		return nil
	})
}

// startStream is a standard stream the program started with, nil where it
// started with none (a window program started from Explorer).
func startStream(index int) *os.File {
	stream := startStreams[index]
	if stream == nil {
		return nil
	}
	handle := windows.Handle(stream.Fd())
	if handle == 0 || handle == windows.InvalidHandle {
		return nil
	}
	if kind, err := windows.GetFileType(handle); err != nil || kind == windows.FILE_TYPE_UNKNOWN {
		return nil
	}
	return stream
}

// waitRestartedServer waits for the server's program started anew, when it
// was, and says how it ended: its exit code, which it said why of itself.
func waitRestartedServer() (bool, error) {
	next := restartedServer.Load()
	if next == nil {
		return false, nil
	}
	// Ctrl+C, or the console closing, reaches the new server too, which
	// stops; this one waits for it rather than end first.
	signal.Notify(make(chan os.Signal, 1), os.Interrupt, syscall.SIGTERM)
	_, _ = commandline.FollowStop()
	err := next.Wait()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return true, commandline.Exited(exit.ExitCode())
	}
	return true, err
}
