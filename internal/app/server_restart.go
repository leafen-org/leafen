package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The server starts again on its data to finish what was asked of it — a
// restore, a standby taking over (replica_standby.go): its next start moves
// the data put together beside it in. A program that runs the server inside
// it (the desktop and phone apps) starts that server again itself, on the
// same data, and the program goes on; any other server starts its program
// anew on the same command line (restartProcess). Through PocketBase's own
// Restart, the desktop app on a Mac started over as a whole, and a server on
// Windows, which Restart refuses, stopped at its takeover's "starting again"
// with neither it nor the old primary taking changes until a person started
// it again (the Windows VM, 2026-12-06).

// serverRestartStoreKey keeps the way a program starts its server again.
const serverRestartStoreKey = "leafen.serverRestart"

// RestartsWith has a program that runs the server inside it start it again
// by restart, which returns once the new server answers.
func RestartsWith(pb core.App, restart func() error) {
	pb.Store().Set(serverRestartStoreKey, restart)
}

// restartServer starts the server again on its data: the program's own way
// where it gave one, else its program anew.
func restartServer(app core.App) error {
	if restart, ok := app.Store().Get(serverRestartStoreKey).(func() error); ok && restart != nil {
		return restart()
	}
	return restartProcess(app)
}
