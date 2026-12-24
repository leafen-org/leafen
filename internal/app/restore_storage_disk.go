package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/osutils"

	"leafen.org/leafen/internal/storedfiles"
)

// The large-file folder may be a disk of its own, mounted in the data folder,
// as when a container is given two volumes. Nothing renames it, nor anything
// out of it, so what a restore from the page, its undoing, a reset or a
// standby's takeover switches of the files stays on that disk: each folder of
// the restore's work — the one put together, the data from before — has its
// part of them in the disk's own .leafen-restore, and a link to it where its
// storage folder would be. What fills or reads the folder goes through the
// link; the start's switch (moveDataAside, moveDataIn) renames, within the
// disk, between the part and the large-file folder. Copies of the data leave
// the parts out (storedfiles.OfRestore).

// errStorageDiskAway is a part on a disk that isn't there now.
func errStorageDiskAway(dataDir string) error {
	return fmt.Errorf("the disk its files are on isn't there now, at %s (is it connected?)", filepath.Join(dataDir, storedfiles.Folder))
}

// storageIsDisk says whether the large-file folder is a disk of its own,
// mounted in the data folder.
func storageIsDisk(dataDir string) bool {
	path := filepath.Join(dataDir, storedfiles.Folder)
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && onOtherDisk(tryRename(path, dataDir))
}

// storageStays says whether a switch leaves the large-file folder where it is
// and switches what it holds: a disk of its own, or one that was and left its
// parts in the folder it is now.
func storageStays(dataDir string) bool {
	_, err := os.Lstat(filepath.Join(dataDir, storedfiles.Folder, storedfiles.RestoreFolder))
	return err == nil || storageIsDisk(dataDir)
}

// storagePart is the part of the files a folder of the work links to, "" for
// a folder that holds its files itself, or none.
func storagePart(dataDir, folder string) string {
	place, err := os.Readlink(filepath.Join(folder, storedfiles.Folder))
	if err != nil || filepath.IsAbs(place) {
		return ""
	}
	part := filepath.Join(folder, place)
	if filepath.Dir(part) != filepath.Join(dataDir, storedfiles.Folder, storedfiles.RestoreFolder) {
		return ""
	}
	return part
}

// storagePartLink says whether a file of a restore put together is the link to
// its part of the files.
func storagePartLink(path string) bool {
	folder := filepath.Dir(path)
	return filepath.Base(path) == storedfiles.Folder && storagePart(restoreWorkDataDir(filepath.Dir(folder)), folder) != ""
}

// ownStoragePart is where the part of a folder of the work is made.
func ownStoragePart(dataDir, folder string) string {
	return filepath.Join(dataDir, storedfiles.Folder, storedfiles.RestoreFolder, filepath.Base(folder))
}

// makeStoragePart gives a folder of the work its part of the files where the
// large-file folder stays (storageStays); one that has it keeps it, and what a
// part of its name holds is its own, never taken away here: the two are on two
// disks, and a power cut may have kept the files moved into the part and not
// the link to it. So the link lasts before anything is moved.
func makeStoragePart(dataDir, folder string) error {
	if !storageStays(dataDir) || storagePart(dataDir, folder) != "" {
		return nil
	}
	part := ownStoragePart(dataDir, folder)
	place, err := filepath.Rel(folder, part)
	if err != nil {
		return err
	}
	if err := errors.Join(os.MkdirAll(part, 0o700), os.MkdirAll(folder, 0o700),
		os.Symlink(place, filepath.Join(folder, storedfiles.Folder))); err != nil {
		return err
	}
	return syncStorageLink(folder, part)
}

// syncStorageLink makes a folder's link and the part it leads to last.
func syncStorageLink(folder, part string) error {
	return errors.Join(syncPath(filepath.Dir(part)), syncPath(filepath.Dir(filepath.Dir(part))), syncPath(folder), syncPath(filepath.Dir(folder)))
}

// nameStoragePart gives a folder renamed since it got its part the part under
// its new name.
func nameStoragePart(dataDir, folder string) error {
	earlier := storagePart(dataDir, folder)
	part := ownStoragePart(dataDir, folder)
	if earlier == "" || earlier == part {
		return nil
	}
	place, err := filepath.Rel(folder, part)
	if err != nil {
		return err
	}
	if err := errors.Join(os.RemoveAll(part), os.Rename(earlier, part)); err != nil {
		return err
	}
	link := filepath.Join(folder, storedfiles.Folder)
	if err := errors.Join(os.Remove(link), os.Symlink(place, link)); err != nil {
		return err
	}
	return syncStorageLink(folder, part)
}

// newRestoreFolder makes a folder of the restore's work afresh, for a restore
// put together in it.
func newRestoreFolder(folder string) error {
	dataDir := restoreWorkDataDir(filepath.Dir(folder))
	// A part left by a folder of this name that is gone isn't this one's.
	if err := errors.Join(dropRestoreFolder(folder), os.RemoveAll(ownStoragePart(dataDir, folder)), os.MkdirAll(folder, 0o700)); err != nil {
		return err
	}
	return makeStoragePart(dataDir, folder)
}

// dropRestoreFolder takes a folder of the restore's work away, with its part
// of the files.
func dropRestoreFolder(folder string) error {
	if part := storagePart(restoreWorkDataDir(filepath.Dir(folder)), folder); part != "" {
		if err := os.RemoveAll(part); err != nil {
			return err
		}
		// With no other part there the folder of them goes too.
		_ = os.Remove(filepath.Dir(part))
	}
	return os.RemoveAll(folder)
}

// dropLoneStorageParts takes away the parts whose folder of the work is gone,
// let go of while their disk wasn't there.
func dropLoneStorageParts(dataDir string) error {
	parts := filepath.Join(dataDir, storedfiles.Folder, storedfiles.RestoreFolder)
	entries, err := os.ReadDir(parts)
	if err != nil {
		// None, or the disk isn't there.
		return nil
	}
	failures := []error{}
	for _, entry := range entries {
		part := filepath.Join(parts, entry.Name())
		if !slices.ContainsFunc([]string{restoreWorkDir(dataDir), filepath.Join(dataDiskWorkFolder(dataDir), standbyFolderName)},
			func(work string) bool { return storagePart(dataDir, filepath.Join(work, entry.Name())) == part }) {
			failures = append(failures, os.RemoveAll(part))
		}
	}
	_ = os.Remove(parts)
	return errors.Join(failures...)
}

// requireStoragePart is an error where a folder of the work can't come in, as
// its files are on another disk than the large-file folder is now: the disk
// went, or came, since it was put aside.
func requireStoragePart(dataDir, folder string) error {
	if part := storagePart(dataDir, folder); part != "" {
		if _, err := os.Stat(part); err != nil {
			return errStorageDiskAway(dataDir)
		}
		return nil
	}
	if _, err := os.Lstat(filepath.Join(folder, storedfiles.Folder)); err == nil && storageIsDisk(dataDir) {
		return fmt.Errorf("its files are on the data folder's disk, and %s is a disk of its own now",
			filepath.Join(dataDir, storedfiles.Folder))
	}
	return nil
}

// storageLeft are the entries of a large-file folder that stays which a
// switch leaves in it: the parts, and what a disk keeps for itself.
func storageLeft(dataDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(dataDir, storedfiles.Folder))
	left := []string{storedfiles.RestoreFolder}
	for _, entry := range entries {
		if diskOwnEntry(entry.Name()) {
			left = append(left, entry.Name())
		}
	}
	return left, err
}

// moveDataAside moves the data folder's entries but those left into a folder
// of the work, all or none of them, once no program holds any (held_files.go).
func moveDataAside(dataDir, folder string, left ...string) error {
	wait := &heldFiles{}
	defer wait.over()
	if slices.Contains(left, storedfiles.Folder) || !storageStays(dataDir) {
		return wait.moveContent(dataDir, folder, left...)
	}
	// Nothing of the files is moved while the data beside them is held.
	if err := wait.freeIn(dataDir, append(slices.Clone(left), storedfiles.Folder)...); err != nil {
		return err
	}
	stays, err := storageLeft(dataDir)
	if err != nil {
		return err
	}
	if err := makeStoragePart(dataDir, folder); err != nil {
		return err
	}
	storage, part := filepath.Join(dataDir, storedfiles.Folder), storagePart(dataDir, folder)
	err = wait.moveContent(storage, part, stays...)
	if err == nil {
		if err = wait.moveContent(dataDir, folder, append(slices.Clone(left), storedfiles.Folder)...); err != nil {
			err = errors.Join(err, osutils.MoveDirContent(part, storage))
		}
	}
	if err != nil {
		// With all of it back, the part goes as it came.
		if os.Remove(part) == nil {
			_ = os.Remove(filepath.Join(folder, storedfiles.Folder))
		}
		return err
	}
	return errors.Join(syncPath(part), syncPath(storage))
}

// moveDataIn moves what a folder of the work holds but the entries left into
// the data folder, once no program holds any of it. Cut off partway, it goes
// on from there.
func moveDataIn(dataDir, folder string, left ...string) error {
	wait := &heldFiles{}
	defer wait.over()
	if part := storagePart(dataDir, folder); part != "" {
		if err := requireStoragePart(dataDir, folder); err != nil {
			return err
		}
		storage := filepath.Join(dataDir, storedfiles.Folder)
		if err := errors.Join(wait.moveContent(part, storage), syncPath(storage), syncPath(part)); err != nil {
			return err
		}
		// The link goes first, for good: without it the part, empty, is of no
		// use, and one that leads nowhere says the disk is gone.
		if err := errors.Join(os.Remove(filepath.Join(folder, storedfiles.Folder)), syncPath(folder)); err != nil {
			return err
		}
		if err := os.Remove(part); err != nil {
			return err
		}
		_ = os.Remove(filepath.Dir(part))
	} else if files := filepath.Join(folder, storedfiles.Folder); storageStays(dataDir) {
		// Put aside while the large-file folder was no disk of its own.
		if info, err := os.Lstat(files); err == nil && info.IsDir() {
			if err := errors.Join(wait.moveContent(files, filepath.Join(dataDir, storedfiles.Folder)), os.Remove(files)); err != nil {
				return err
			}
		}
	}
	return wait.moveContent(folder, dataDir, left...)
}

// clearStorage takes the files out of the large-file folder, or the folder
// with them where it isn't a disk of its own.
func clearStorage(dataDir string) error {
	storage := filepath.Join(dataDir, storedfiles.Folder)
	if !storageStays(dataDir) {
		return os.RemoveAll(storage)
	}
	stays, err := storageLeft(dataDir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(storage)
	for _, entry := range entries {
		if !slices.Contains(stays, entry.Name()) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(storage, entry.Name())))
		}
	}
	return err
}

// syncStoragePart makes a put-together folder's part of the files durable, or
// the link to it alone where the disk has the files already (settled).
func syncStoragePart(dataDir, folder string, settled bool) error {
	part := storagePart(dataDir, folder)
	if part == "" {
		return nil
	}
	if _, err := os.Stat(part); errors.Is(err, fs.ErrNotExist) {
		return errStorageDiskAway(dataDir)
	}
	if settled {
		return syncStorageLink(folder, part)
	}
	return errors.Join(syncRestoredTree(part, syncWritten), syncStorageLink(folder, part))
}
