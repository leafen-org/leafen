package app

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// What a running server leaves for its next start — a restore asked of the
// page, its undoing, one service's, the server's reset, a move to this
// server, a standby's takeover, the first setup's restore, and a service's
// switch that stopped midway — is done by a server's start alone, once it
// holds the data folder (registerPendingRestore). It moves the data aside and
// other data in: done by another command while the server runs, a nightly
// `leafen backup` say, it took the data from under that server, which went on
// saving into the data put aside, and what people wrote from then on was
// gone at its next start.
//
// So any other command leaves it: it works on the data as it is until then,
// saying what waits, and stops where a start was cut off halfway through it,
// as the folder then holds neither the data from before nor what comes in.
// Bringing the data up to date for this program is a server's as well while
// one runs on it (leaveUpdateToServer).

// serverUpdateWait is how long a command waits for a server that just
// started to begin bringing its data up to date.
const serverUpdateWait = 20 * time.Second

// startWorkWaits says whether the data folder may hold something left for a
// server's start, or kept from what one did.
func startWorkWaits(dataDir string) bool {
	for _, place := range []string{core.LocalBackupsDirName, dataDiskWorkName} {
		if _, err := os.Lstat(filepath.Join(dataDir, place, restoreWorkDirName)); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return serviceSwitchWaits(dataDir)
}

// beginStartWork has the folder for this server's start alone, while it does
// what was left for it: no other server's, and no command opens the data
// meanwhile. The turn it gives back ends that; the folder stays its own.
func beginStartWork(app core.App) (func(), error) {
	if !startWorkWaits(app.DataDir()) {
		return func() {}, nil
	}
	if err := takeServerDataLock(app); err != nil {
		return nil, err
	}
	return takeDataOpeningTurn(app.DataDir())
}

// waitingStartWork is what waits for the server's start, nil for none, for a
// process that isn't one: an error where a start was cut off halfway through
// it, as the data folder holds no whole data until a start has finished it.
func waitingStartWork(dataDir string) (*pendingRestore, error) {
	if !startWorkWaits(dataDir) {
		return nil, nil
	}
	pending := &pendingRestore{}
	if err := readRestoreFile(filepath.Join(restoreWorkDir(dataDir), restorePendingName), pending); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("what waits for the server's next start in the data folder %s can't be read: %w", dataDir, err)
	}
	if pending.Phase != restorePhaseReady {
		return nil, fmt.Errorf("the data folder %s is halfway through %s, which the server finishes as it starts: %s, or wait until it has started, "+
			"and run this again; nothing was done", dataDir, pending.named(), serverStartWords())
	}
	return pending, nil
}

// leaveStartWork has a command that isn't a server's start leave what waits
// for one, as the data is about to open: it says on standard error that it
// works on the data from before it.
func leaveStartWork(app core.App) error {
	if processServes(app) {
		return nil
	}
	pending, err := waitingStartWork(app.DataDir())
	if err == nil && pending != nil {
		fmt.Fprintf(os.Stderr, "leafen: %s waits for the server's next start; this command works on the data as it is until then\n", pending.named())
	}
	return err
}

// named is what waits, as a command's line names it.
func (pending *pendingRestore) named() string {
	switch {
	case pending.Kind == restoreKindReset:
		return "the server's reset"
	case pending.Kind == restoreKindUndo:
		return "undoing the restore of the backup " + pending.Snapshot
	case pending.Kind == restoreKindService:
		return "the restore of " + pending.Service + "'s data from the backup " + pending.Snapshot
	case pending.TakesOver:
		return "taking the replica over"
	}
	return "the restore of the backup " + pending.Snapshot
}

// leaveUpdateToServer has a command whose program is newer than the data
// leave bringing it up to date to the server running on it: one starting now
// does it, and the command waits; one that runs an earlier program would have
// its tables changed under it, and the command stops. With no server on the
// folder the command does it, as it always has (runProductMigrations).
func leaveUpdateToServer(app core.App) error {
	dataDir := app.DataDir()
	if processServes(app) {
		return nil
	}
	latest, said := productMigrations[len(productMigrations)-1].version, false
	for began, waiting := time.Now(), time.Now(); ; time.Sleep(250 * time.Millisecond) {
		if served, err := dataFolderServed(dataDir); err != nil || !served {
			return err
		}
		version, err := dataSchemaBeside(dataDir)
		if err != nil || version >= latest {
			return err
		}
		if !said && time.Since(began) > time.Second {
			said = true
			fmt.Fprintln(os.Stderr, "leafen: waiting for the server running on this data folder to bring its data up to date for this version")
		}
		// The server bringing it up to date has this turn meanwhile.
		asked := time.Now()
		release, err := takeMigrationTurn(dataDir)
		if err != nil {
			return err
		}
		release()
		if time.Since(asked) > 150*time.Millisecond {
			waiting = time.Now()
		}
		if time.Since(waiting) > serverUpdateWait {
			return fmt.Errorf("the server running on the data folder %s is an earlier Leafen than this program, which would change its data "+
				"under it (from schema %d to %d): start the server again with this version first, or run this with the program it runs; "+
				"nothing was done", dataDir, version, latest)
		}
	}
}

// dataFolderServed says whether a server holds the data folder, in another
// process.
func dataFolderServed(dataDir string) (bool, error) {
	file, err := os.OpenFile(filepath.Join(dataDir, serverDataLockName), os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	defer file.Close()
	unlock, free, err := trySharedBackupFileLock(file)
	if err != nil || !free {
		return !free, err
	}
	return false, unlock()
}

// openDataBeside opens data.db to read, beside the server that has it open.
func openDataBeside(dataDir string) (*sql.DB, error) {
	path := filepath.ToSlash(filepath.Join(dataDir, dataDatabaseFile))
	return datafiles.OpenDatabase("file:" + (&url.URL{Path: path}).EscapedPath() + "?mode=ro&_pragma=busy_timeout(5000)")
}

// dataSchemaBeside is the schema the data is at, read beside the server that
// has it open; 0 for data not there yet.
func dataSchemaBeside(dataDir string) (int, error) {
	if _, err := os.Stat(filepath.Join(dataDir, dataDatabaseFile)); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	database, err := openDataBeside(dataDir)
	if err != nil {
		return 0, err
	}
	defer database.Close()
	tables, version := 0, 0
	if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, productMigrationsTable).Scan(&tables); err != nil ||
		tables == 0 {
		return 0, err
	}
	err = database.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM ` + productMigrationsTable).Scan(&version)
	return version, err
}

// openedData is data.db as a command opened it, while no server's start
// changed it.
var openedData os.FileInfo

func noteOpenedData(app core.App) {
	if info, err := os.Stat(filepath.Join(app.DataDir(), dataDatabaseFile)); err == nil && !processServes(app) {
		openedData = info
	}
}

// requireOpenedData is an error where a server's start put other data in
// while a command copied the data it had opened: the copy's records would be
// of the one, and its files of the other.
func requireOpenedData(dataDir string) error {
	if openedData == nil {
		return nil
	}
	if now, err := os.Stat(filepath.Join(dataDir, dataDatabaseFile)); err != nil || !os.SameFile(openedData, now) {
		return errors.New("the server started on other data meanwhile, as a restore asked of it; run this again")
	}
	return nil
}
