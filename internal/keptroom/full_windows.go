//go:build windows

package keptroom

import (
	"errors"

	"golang.org/x/sys/windows"
)

// fullOnWindows is Windows' word for a full disk: ERROR_DISK_FULL, and
// ERROR_HANDLE_DISK_FULL for a file that can't grow.
func fullOnWindows(err error) bool {
	return errors.Is(err, windows.ERROR_DISK_FULL) || errors.Is(err, windows.ERROR_HANDLE_DISK_FULL)
}
