package app

import (
	"errors"
	"os"
	"syscall"
)

// syncWritten hands a file's contents, or a folder's entries, to the drive. A
// drive may hold what it is handed in a cache of its own, which one full sync
// of anything on it flushes for all (syncPath): a full sync each took some
// milliseconds, a plain one a few hundredths of one, so what makes many files
// last syncs each with this and ends with one of those.
func syncWritten(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(syscall.Fsync(int(file.Fd())), file.Close())
}
