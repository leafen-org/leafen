//go:build !windows

package app

// diskFullOnWindows: elsewhere ENOSPC and EDQUOT say it.
func diskFullOnWindows(error) bool { return false }
