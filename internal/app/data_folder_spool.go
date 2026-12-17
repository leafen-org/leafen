package app

import (
	"os"
	"path/filepath"
	"strings"
)

// What the server spools on its way — a built-in app read to install it, an
// app's package or a backup on its way in or out, a file whose words are
// read — goes in its data folder, never the system's temporary folder: the
// published image writes nothing outside its data volume, and a small or
// memory-held /tmp needn't hold tens of megabytes. A server's start clears
// what a stopped one left (registerServerDataLock); any other start clears it
// once it has lain a day, as the rest of the folder.

const serverSpoolPrefix = "spool-"

// serverSpoolDir is a new folder for a spool, which the caller removes.
func serverSpoolDir(dataDir, name string) (string, error) {
	root := leafenTempDir(dataDir)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(root, serverSpoolPrefix+name+"-*")
}

// serverSpoolFile is a new file to spool into, which the caller closes and
// removes.
func serverSpoolFile(dataDir, name string) (*os.File, error) {
	root := leafenTempDir(dataDir)
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	return os.CreateTemp(root, serverSpoolPrefix+name+"-*")
}

// dropServerSpools clears the spools of a server that stopped with them, for
// the server that now holds the data folder. A backup file's it leaves while
// another process makes one — the command line's, begun before this start —
// which holds the stored files' lease (stored_files_backup_lease.go).
func dropServerSpools(dataDir string) {
	root := leafenTempDir(dataDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	release, alone, err := tryStoredFilesClearLease(dataDir)
	if err == nil && alone {
		defer release()
	}
	for _, entry := range entries {
		name, spooled := strings.CutPrefix(entry.Name(), serverSpoolPrefix)
		if !spooled || (!alone && strings.HasPrefix(name, backupPackSpool)) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(root, entry.Name()))
	}
}

// makeContainerTempDir makes the temporary folder a container names inside its
// data volume (the image sets TMPDIR there), so what the libraries put in the
// temporary folder — an upload too large for memory, SQLite's own files —
// stays in the volume too. It is made before anything uses it.
func makeContainerTempDir() {
	if folder := os.Getenv("TMPDIR"); folder != "" && os.Getenv(containerRuntimeEnvironment) != "" {
		// Unmade, a write that needs it says so itself.
		_ = os.MkdirAll(folder, 0o700)
	}
}
