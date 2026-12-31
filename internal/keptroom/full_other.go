//go:build !windows

package keptroom

// fullOnWindows: elsewhere ENOSPC and EDQUOT say it.
func fullOnWindows(error) bool { return false }
