package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"leafen.org/leafen/internal/storedfiles"
)

// A restore into a new data folder puts the backup together beside it and
// renames its folders into place. A folder of it may be a disk of its own,
// mounted or linked there — the large files' on a larger one, as when a
// container is given two volumes —, which neither goes aside nor takes the
// restored one's place by a rename: a restore there always failed. What such
// a folder gets is put together on its own disk, in a folder in it, so the
// data folder's disk needn't have room for it, and what is in the two
// changes places with renames there.

// mountedFolder is a folder of the data folder on another disk than it.
type mountedFolder struct {
	name, path string
	// staged holds what the restore brings, and before what was there.
	staged, before string
	// moves are the renames made, for taking them back.
	moves [][2]string
}

type mountedFolders []*mountedFolder

// stageMountedFolders finds the data folder's folders on disks of their own,
// and has extractedRoot's of the same names lead to where each one's part of
// the restore is put together.
func stageMountedFolders(dataRoot, extractedRoot string) (_ mountedFolders, err error) {
	folders := mountedFolders{}
	defer func() {
		if err != nil {
			folders.drop()
		}
	}()
	entries, err := os.ReadDir(dataRoot)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !restoreEntryIsDir(dataRoot, entry) || slices.Contains(restoreWorkEntries(dataRoot, extractedRoot), entry.Name()) {
			continue
		}
		folder := &mountedFolder{name: entry.Name(), path: filepath.Join(dataRoot, entry.Name())}
		if !onOtherDisk(tryRename(folder.path, dataRoot)) {
			continue
		}
		folders = append(folders, folder)
		if folder.staged, err = os.MkdirTemp(folder.path, ".leafen-restoring-"); err != nil {
			return nil, err
		}
		if folder.before, err = os.MkdirTemp(folder.path, ".leafen-before-"); err != nil {
			return nil, err
		}
		if err = os.Symlink(folder.staged, filepath.Join(extractedRoot, folder.name)); err != nil {
			return nil, err
		}
	}
	return folders, nil
}

// settle has extractedRoot hold its own part alone, once the backup is put
// together.
func (folders mountedFolders) settle(extractedRoot string) error {
	for _, folder := range folders {
		if err := os.Remove(filepath.Join(extractedRoot, folder.name)); err != nil {
			return err
		}
	}
	return nil
}

// place puts what the restore brings in each folder, what was there going
// aside; one that can't puts back what was there in all of them.
func (folders mountedFolders) place(synchronize func(string) error) error {
	for _, folder := range folders {
		if err := folder.place(synchronize); err != nil {
			return errors.Join(err, folders.takeBack())
		}
	}
	return nil
}

func (folder *mountedFolder) place(synchronize func(string) error) error {
	// The stored files the disk has already (restoredFiles).
	sync := syncRestoredTree
	if folder.name == storedfiles.Folder {
		sync = func(staged string, synchronize func(string) error) error { return synchronize(staged) }
	}
	if err := sync(folder.staged, synchronize); err != nil {
		return err
	}
	there, err := os.ReadDir(folder.path)
	if err != nil {
		return err
	}
	for _, entry := range there {
		path := filepath.Join(folder.path, entry.Name())
		if path == folder.staged || path == folder.before || diskOwnEntry(entry.Name()) {
			continue
		}
		if err := folder.move(path, filepath.Join(folder.before, entry.Name())); err != nil {
			return err
		}
	}
	coming, err := os.ReadDir(folder.staged)
	if err != nil {
		return err
	}
	for _, entry := range coming {
		if err := folder.move(filepath.Join(folder.staged, entry.Name()), filepath.Join(folder.path, entry.Name())); err != nil {
			return err
		}
	}
	return syncPath(folder.path)
}

func (folder *mountedFolder) move(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	folder.moves = append(folder.moves, [2]string{from, to})
	return nil
}

// takeBack has each folder hold what it did before place.
func (folders mountedFolders) takeBack() error {
	failures := []error{}
	for _, folder := range folders {
		for _, made := range slices.Backward(folder.moves) {
			failures = append(failures, os.Rename(made[1], made[0]))
		}
		folder.moves = nil
	}
	return errors.Join(failures...)
}

// settled says whether every folder holds what it did before place.
func (folders mountedFolders) settled() bool {
	for _, folder := range folders {
		if left, err := os.ReadDir(folder.before); len(folder.moves) > 0 || err != nil || len(left) > 0 {
			return false
		}
	}
	return true
}

// drop lets go of what the restore brought and didn't place, and of what was
// there before it, which a fresh data folder's start made.
func (folders mountedFolders) drop() {
	for _, folder := range folders {
		for _, path := range []string{folder.staged, folder.before} {
			if path != "" {
				_ = os.RemoveAll(path)
			}
		}
	}
}

// names are the folders' in the data folder, which stay where they are.
func (folders mountedFolders) names() []string {
	names := []string{}
	for _, folder := range folders {
		names = append(names, folder.name)
	}
	return names
}

// restoreEntryIsDir says whether an entry of a data folder is a folder, or a
// link to one.
func restoreEntryIsDir(root string, entry fs.DirEntry) bool {
	if entry.Type()&fs.ModeSymlink == 0 {
		return entry.IsDir()
	}
	leads, err := os.Stat(filepath.Join(root, entry.Name()))
	return err == nil && leads.IsDir()
}

// diskOwnEntry says whether a name is one of those a computer keeps in a folder
// for itself: what a disk does at its top, as a folder that is one of its own
// holds, and what a file manager leaves in one it showed (how it looked, its
// pictures' thumbnails), which made an empty folder opened once in the Finder
// one a restore turned away. None of it is data, and often it isn't Leafen's
// to read or move.
func diskOwnEntry(name string) bool {
	switch name {
	case "lost+found", ".fseventsd", ".Spotlight-V100", ".Trashes", ".TemporaryItems", ".DocumentRevisions-V100",
		"System Volume Information", "$RECYCLE.BIN",
		".DS_Store", "._.DS_Store", ".localized", "Thumbs.db", "desktop.ini":
		return true
	}
	return false
}
