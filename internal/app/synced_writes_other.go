//go:build !darwin

package app

// syncWritten makes a file's contents, or a folder's entries, durable. Here a
// file's sync reaches past the drive's own cache by itself
// (synced_writes_darwin.go).
func syncWritten(path string) error { return syncPath(path) }
