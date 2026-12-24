package app

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"leafen.org/leafen/internal/storedfiles"
)

// The large files a backup puts back may be half a million, each in a folder
// of its own. Waiting for the disk to have each as it is written takes hours
// on a slow one, and going through all of them again once they are there to
// wait for them then reads the whole tree back, in an order that has nothing
// to do with the disk's, on a server whose memory holds none of it any more.
// So the disk is waited for some thousands of files at a time, while the
// system still has them at hand, and once more for the folders that hold
// their folders: what is left to a restore's last step is the rest of the
// data folder (syncRestoredBeside).

const (
	// restoredFilesWindow and restoredBytesWindow are how many files, or how
	// much of them, go back between two waits.
	restoredFilesWindow = 2048
	restoredBytesWindow = 64 << 20
)

// restoredFiles puts files of a backup back under a folder, and has the disk
// hold them.
type restoredFiles struct {
	folder string
	disk   *writtenDisk
	// waiting are the files put back since the disk last had them all.
	waiting []string
	bytes   int64
	// above are the folders that hold the files' folders.
	above map[string]struct{}
}

// restoredStoredFiles puts a backup's stored files back into a data folder
// being put together.
func restoredStoredFiles(dataRoot string) *restoredFiles {
	return &restoredFiles{folder: filepath.Join(dataRoot, storedfiles.Folder)}
}

// put has write make the file of so many bytes at place, a path in the folder
// with slashes.
func (files *restoredFiles) put(place string, bytes int64, write func(path string) error) error {
	path := filepath.Join(files.folder, filepath.FromSlash(place))
	if err := files.makeFolder(filepath.Dir(path)); err != nil {
		return err
	}
	if err := write(path); err != nil {
		return err
	}
	files.waiting, files.bytes = append(files.waiting, path), files.bytes+bytes
	if len(files.waiting) < restoredFilesWindow && files.bytes < restoredBytesWindow {
		return nil
	}
	return files.settle()
}

// makeFolder makes a folder of files, with those above it.
func (files *restoredFiles) makeFolder(folder string) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if files.disk == nil {
		disk, err := openWrittenDisk(files.folder)
		if err != nil {
			return err
		}
		files.disk, files.above = disk, map[string]struct{}{}
	}
	for len(folder) > len(files.folder) {
		folder = filepath.Dir(folder)
		if _, noted := files.above[folder]; noted {
			break
		}
		files.above[folder] = struct{}{}
	}
	return nil
}

// settle waits for the disk to have the files put back so far, and the
// folders they are in.
func (files *restoredFiles) settle() error {
	waiting := files.waiting
	files.waiting, files.bytes = files.waiting[:0], 0
	if told, err := files.disk.flush(); told || err != nil {
		return err
	}
	last := ""
	for _, path := range waiting {
		if err := syncWritten(path); err != nil {
			return err
		}
		// The files of a folder come together.
		if folder := filepath.Dir(path); folder != last {
			if err := syncWritten(folder); err != nil {
				return err
			}
			last = folder
		}
	}
	return nil
}

// finish waits for the rest: once it is done without an error, the disk has
// every file put back and the folders they are in.
func (files *restoredFiles) finish() error {
	if files.disk == nil {
		// None was put back.
		if err := syncPath(files.folder); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if err := files.settle(); err != nil {
		return err
	}
	for folder := range files.above {
		if err := syncWritten(folder); err != nil {
			return err
		}
	}
	return syncPath(files.folder)
}

// close lets go of the disk.
func (files *restoredFiles) close() {
	if files.disk != nil {
		_ = files.disk.folder.Close()
		files.disk = nil
	}
}

// putInDataFolder has write make a file of a backup at place, its path in the
// data folder dataRoot is put together as: a stored file through files, and
// any other, one of a few, as the restore's last step waits for it.
func (files *restoredFiles) putInDataFolder(dataRoot, place string, bytes int64, write func(path string) error) error {
	if stored, ok := strings.CutPrefix(place, storedfiles.Folder+"/"); ok {
		return files.put(stored, bytes, write)
	}
	path := filepath.Join(dataRoot, filepath.FromSlash(place))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return write(path)
}
