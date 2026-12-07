//go:build windows

package app

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// startupDataFileHeld says whether another program holds one of the data
// folder's databases open without sharing it, as Windows' backup, sync and
// antivirus programs may: SQLite then only says it can't open the file
// (14), which tells nothing of who holds it.
func startupDataFileHeld(dataDir string) bool {
	for _, name := range []string{"data.db", "auxiliary.db"} {
		file, err := os.OpenFile(filepath.Join(dataDir, name), os.O_RDWR, 0)
		if err == nil {
			_ = file.Close()
			continue
		}
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return true
		}
	}
	return false
}
