//go:build !windows

package app

// Only Windows keeps a file a program has open from being renamed
// (held_files.go).

func heldByProgram(string) bool { return false }

func openInProgram(string) bool { return false }

func renameRefusedForHeld(error) (sure, maybe bool) { return false, false }
