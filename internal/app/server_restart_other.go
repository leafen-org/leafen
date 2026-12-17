//go:build !windows

package app

import (
	"os"
	"syscall"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// restartProcess replaces the process with the server's program started
// anew on the same command line, as PocketBase's Restart does, once the
// server's parts have stopped and its data closed — unless a stop came
// meanwhile (serverRestartGoesOn), which then ends the program instead.
func restartProcess(app core.App) error {
	program, err := os.Executable()
	if err != nil {
		return err
	}
	event := &core.TerminateEvent{IsRestart: true}
	event.App = app
	return app.OnTerminate().Trigger(event, func(event *core.TerminateEvent) error {
		_ = event.App.ClearBootstrap()
		if !serverRestartGoesOn(event) {
			return nil
		}
		err := syscall.Exec(program, os.Args, os.Environ())
		// The program didn't start anew: its data opens here again, as Restart has it.
		if openErr := event.App.Bootstrap(); openErr != nil {
			event.App.Logger().Error("the server couldn't open its data again", "error", openErr)
		}
		return err
	})
}

// waitRestartedServer: the process was replaced, so none started beside it.
func waitRestartedServer() (bool, error) { return false, nil }
