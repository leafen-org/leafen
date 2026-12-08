//go:build (darwin && !ios) || windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// The version switch (update_helper.go) also keeps its data copy outside the
// app's data folder: in the home folder, under a name that isn't the app's,
// so an app uninstaller or cleaner that removes the app with its data folder
// leaves it. It is there only while a switch is under way: the helper removes
// it once the new version came up, once it put the old data back whole, and
// when nothing was switched. It stays only when a switch stopped halfway —
// its helper ended before it could tell — until a later start settles that
// switch the same way (update_helper.go watch).

// updateCopyReadMe, written last, says the copy beside it is whole and what
// it is to whoever finds it.
const updateCopyReadMe = "README.txt"

// updateCopyRoot is where the switch keeps its copies outside the data
// folder: ~/.leafen/update-copy for the person's own data (on Windows
// %USERPROFILE%\.leafen\update-copy), or beside a data
// folder a developer named (LEAFEN_DESKTOP_DATA_DIR), so test data never
// writes into the person's home and two test data folders never share one.
func updateCopyRoot() (string, error) {
	if dir := os.Getenv(localDataDirEnvironment); dir != "" {
		return filepath.Clean(dir) + "-update-copy", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".leafen", "update-copy"), nil
}

// keepOutside copies the data kept for a switch (keepData) to the copy
// outside the data folder, <root>/<old version>/data. A copy that can't be
// made is only noted: the switch still has the one beside the updates.
func keepOutside(dir, kept, data string, staged *StagedUpdate) {
	root, err := updateCopyRoot()
	if err != nil {
		switchLog(dir, "no copy outside the data folder: %v", err)
		return
	}
	into := filepath.Join(root, filepath.Base(staged.From))
	_ = os.RemoveAll(into)
	if err := os.MkdirAll(into, 0o700); err != nil {
		switchLog(dir, "no copy outside the data folder: %v", err)
		return
	}
	// The folders above it are the person's alone, as the data folder is.
	_ = os.Chmod(root, 0o700)
	if os.Getenv(localDataDirEnvironment) == "" {
		_ = os.Chmod(filepath.Dir(root), 0o700)
	}
	if err := keepCopyOf(kept, filepath.Join(into, "data")); err != nil {
		_ = os.RemoveAll(into)
		switchLog(dir, "no copy outside the data folder: %v", err)
		return
	}
	readMe := fmt.Sprintf("Leafen's data as it was before the update from %s to %s (%s).\n\n"+
		"Leafen removes this folder once the update has gone through or been rolled back;\n"+
		"it stays only when an update stopped halfway. To use it, quit Leafen, put the\n"+
		"contents of the data folder here in place of those of\n%s\n"+
		"and open Leafen again. See docs/guide/troubleshooting.md in Leafen's repository.\n",
		staged.From, staged.Version, time.Now().UTC().Format(time.RFC3339), data)
	if err := os.WriteFile(filepath.Join(into, updateCopyReadMe), []byte(readMe), 0o600); err != nil {
		_ = os.RemoveAll(into)
		switchLog(dir, "no copy outside the data folder: %v", err)
		return
	}
	switchLog(dir, "the data is also kept in %s", into)
}

// dropOutside removes a switch's copy outside the data folder, and the
// folders above it when nothing else is in them.
func dropOutside(dir, version string) {
	root, err := updateCopyRoot()
	if err != nil {
		return
	}
	into := filepath.Join(root, filepath.Base(version))
	if _, err := os.Stat(into); err != nil {
		return
	}
	if err := os.RemoveAll(into); err != nil {
		switchLog(dir, "the copy in %s couldn't be removed: %v", into, err)
		return
	}
	if os.Remove(root) == nil && os.Getenv(localDataDirEnvironment) == "" {
		_ = os.Remove(filepath.Dir(root))
	}
}
