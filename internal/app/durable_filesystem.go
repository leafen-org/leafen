package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"leafen.org/leafen/internal/storedfiles"
)

// syncPath makes a file's contents, or a folder's entries, durable. Windows
// flushes a file only through a handle that may write it: one opened to read
// is refused with "Access is denied" (2026-11-19: every restore there failed
// at its first file, "sync …\auxiliary.db: Access is denied."), so there a
// file opens to write, changing nothing. Windows can't flush a folder at all
// (its handle refuses the same way) and NTFS journals a folder's entries
// itself, so there a folder's sync is done once it opens.
func syncPath(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		info, err := file.Stat()
		if err != nil || info.IsDir() {
			return errors.Join(err, file.Close())
		}
		if err := file.Close(); err != nil {
			return err
		}
		if file, err = os.OpenFile(path, os.O_WRONLY, 0); err != nil {
			return err
		}
	}
	return errors.Join(file.Sync(), file.Close())
}

func syncDirectory(path string) error {
	return syncPath(path)
}

// syncRestoredTree makes what a restore put together under root last, before
// anything follows it: what fills it doesn't wait for the disk
// (restoreScheduledBackupFile). The writes go out to the disk together first,
// where the system can; then each file, and each folder once what it holds is
// done, is synced by synchronize — syncWritten, or what asks more of it —,
// and then the drive as a whole.
func syncRestoredTree(root string, synchronize func(string) error) error {
	folder, err := os.Open(root)
	if err != nil {
		return err
	}
	// What the system can't do here, each file's own sync does.
	_ = diskWriteback(folder)
	if err := folder.Close(); err != nil {
		return err
	}
	return errors.Join(syncRestoredEntries(root, "", synchronize), syncPath(root))
}

// syncRestoredBeside is syncRestoredTree for a data folder whose stored files
// the disk has already (restoredFiles): it goes through the rest.
func syncRestoredBeside(root string, synchronize func(string) error) error {
	return errors.Join(syncRestoredEntries(root, storedfiles.Folder, synchronize), syncPath(root))
}

// syncRestoredEntries syncs what root holds, then root; the folder in it
// named done isn't gone through.
func syncRestoredEntries(root, done string, synchronize func(string) error) error {
	if err := visitDirectoryEntries(root, func(path string, entry fs.DirEntry) error {
		if entry.Type().IsRegular() {
			return synchronize(path)
		}
		if !entry.IsDir() && !storagePartLink(path) {
			return fmt.Errorf("restore contains an unsupported entry: %s", filepath.Base(path))
		}
		return nil
	}); err != nil {
		return err
	}
	if err := visitDirectoryEntries(root, func(path string, entry fs.DirEntry) error {
		if entry.IsDir() && (done == "" || entry.Name() != done) {
			return syncRestoredEntries(path, "", synchronize)
		}
		return nil
	}); err != nil {
		return err
	}
	return synchronize(root)
}

// visitDirectoryEntries hands visit what root holds, as its listing names
// them: asking the disk after each, in no order it keeps them in, took a
// server with little memory longer than all else.
func visitDirectoryEntries(root string, visit func(string, fs.DirEntry) error) error {
	directory, err := os.Open(root)
	if err != nil {
		return err
	}
	defer directory.Close()
	for {
		entries, err := directory.ReadDir(256)
		for _, entry := range entries {
			if err := visit(filepath.Join(root, entry.Name()), entry); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}
