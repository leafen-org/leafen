//go:build !windows

package app

// startupDataFileHeld: elsewhere another program holding the database locks
// it as SQLite does, which SQLite says itself (busy, locked).
func startupDataFileHeld(string) bool { return false }
