//go:build darwin && !ios

package main

import (
	"errors"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Where the Mac app can't switch versions (update_place.go): the switch
// renames the app's bundle in its folder (swapInto, update_swap_darwin.go).
// An app opened straight from its disk image, or one macOS runs from a
// read-only copy of its own (App Translocation: a downloaded app opened
// before it was moved), can't be renamed, nor one in a folder this macOS user
// can't change (a standard user's /Applications).

// switchPlace says why an app installed at target can't be switched where it
// is, or "" when it can.
func switchPlace(target string) string {
	folder := filepath.Dir(target)
	if strings.Contains(target, "/AppTranslocation/") {
		return placeReadOnly
	}
	stat := unix.Statfs_t{}
	if unix.Statfs(folder, &stat) == nil && stat.Flags&unix.MNT_RDONLY != 0 {
		return placeReadOnly
	}
	if err := unix.Access(folder, unix.W_OK); err != nil {
		if errors.Is(err, unix.EROFS) {
			return placeReadOnly
		}
		if errors.Is(err, unix.EACCES) || errors.Is(err, unix.EPERM) {
			return placeLocked
		}
	}
	return ""
}
