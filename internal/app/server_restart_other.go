//go:build !windows

package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// restartProcess replaces the process with the server's program started
// anew on the same command line (PocketBase's Restart).
func restartProcess(app core.App) error { return app.Restart() }

// waitRestartedServer: the process was replaced, so none started beside it.
func waitRestartedServer() (bool, error) { return false, nil }
