//go:build darwin && !ios

package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// What the Mac's version switch copies (update_helper.go): the app for the
// helper to run from, and files as APFS clones (the data as the old version
// left it, update_keep.go).
//
// The helper runs from a whole copy of the app. macOS ends a program of a
// signed and notarized app at once when it runs outside its bundle: the
// signature names the bundle's Info.plist and sealed files. A helper that was
// the program alone never ran (2026-12-04, every published build: SIGKILL
// before its first instruction), the version stayed ready, and every start
// of the app handed off to it again and ended — the app never opened.

// copyAppForHelper copies the whole installed app beside the updates for
// the helper to run from, answering its program there. On the app's own disk
// the copy is a clone, taking no room until one of the two changes.
func copyAppForHelper(dir, bundle, program string) (string, error) {
	into := filepath.Join(dir, updateHelperCopy)
	_ = os.RemoveAll(into)
	if err := os.MkdirAll(into, 0o700); err != nil {
		return "", err
	}
	copied := filepath.Join(into, filepath.Base(bundle))
	if err := cloneOrCopy(bundle, copied); err != nil {
		_ = os.RemoveAll(into)
		return "", err
	}
	return filepath.Join(copied, "Contents", "MacOS", program), nil
}

// cloneOrCopy copies a file or folder: as an APFS clone where it can, file
// by file otherwise (another disk or file system).
func cloneOrCopy(from, to string) error {
	if err := unix.Clonefile(from, to, unix.CLONE_NOFOLLOW); err == nil {
		return nil
	}
	_ = os.RemoveAll(to)
	if err := copyTree(from, to); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	return nil
}

// keepCopyOf copies the switch's data copy to its copy outside the data
// folder (update_copy.go): as clones, as the copy itself was made.
func keepCopyOf(kept, into string) error { return cloneOrCopy(kept, into) }
