//go:build (darwin && !ios) || windows

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"leafen.org/leafen/internal/keptroom"
)

// The data a version switch keeps (update_helper.go): a copy of the data
// folder as the old version left it, made before the new version runs, put
// back when the new version doesn't come up.

const (
	// updateHelperCopy is the folder the helper's copy of the app is in.
	updateHelperCopy = "update-helper"
	// updateKeptMark says the data copy beside the old app is whole.
	updateKeptMark = "data.complete"
	// The data folder's entries the switch neither copies nor puts back: the
	// updates themselves, the backups, which only ever gain files and may be
	// large, and the room the server keeps on the disk, which holds nothing.
	updateBackupsFolder = "backups"
)

// keptOutOfSwitch says whether a data folder entry stays out of the copy and
// out of putting it back.
func keptOutOfSwitch(name string) bool {
	return name == updatesFolder || name == updateBackupsFolder || name == keptroom.Name
}

// keepData copies the data as the old version left it into keep: every
// entry of the data folder but the updates and the backups, so whatever the
// new version changes as it brings the data up to date — the database, the
// files, the settings beside them — comes back whole.
func keepData(data, keep string) error {
	entries, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(keep, 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		if keptOutOfSwitch(entry.Name()) {
			continue
		}
		if err := cloneOrCopy(filepath.Join(data, entry.Name()), filepath.Join(keep, entry.Name())); err != nil {
			return fmt.Errorf("couldn't keep %s: %w", entry.Name(), err)
		}
	}
	return os.WriteFile(filepath.Join(filepath.Dir(keep), updateKeptMark), []byte("ok"), 0o600)
}

// dataKeptWhole says whether a switch's data copy was finished.
func dataKeptWhole(keep string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(keep), updateKeptMark))
	return err == nil
}

// restoreData puts the kept data back: what the new version left goes
// aside (into aside) and the copy takes its place. The new version never
// answered, so nobody worked in what goes aside.
func restoreData(data, keep, aside string) error {
	kept, err := os.ReadDir(keep)
	if err != nil {
		return err
	}
	current, err := os.ReadDir(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(aside, 0o700); err != nil {
		return err
	}
	var failed error
	for _, entry := range current {
		if keptOutOfSwitch(entry.Name()) {
			continue
		}
		path := filepath.Join(data, entry.Name())
		if moveAside(path, filepath.Join(aside, entry.Name())) != nil {
			if err := os.RemoveAll(path); err != nil {
				failed = err
			}
		}
	}
	for _, entry := range kept {
		if err := moveAside(filepath.Join(keep, entry.Name()), filepath.Join(data, entry.Name())); err != nil {
			failed = err
		}
	}
	return failed
}
