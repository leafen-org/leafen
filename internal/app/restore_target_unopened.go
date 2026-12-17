package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restore goes only into a folder that holds nothing of Leafen's people or
// pages (requireFreshRestoreTarget), and one that does is turned away before
// the server's start opens it: the start brings a database up to date as it
// opens it, so a newer Leafen's restore pointed at a server's data by mistake
// left that data at its newer schema — the refusal said the folder was left
// as it was, and the server's own release then couldn't open it (2026-12-11).
// The folder's database is read as it is, without writing anything; rows
// still only in its write-ahead log aren't seen here, and the command's own
// check after the start turns such a folder away as before.
//
// A server that only started, its first setup not done, leaves a folder that
// holds nothing of anyone's, and a restore takes it as it takes an empty one:
// whoever moves to a new server starts it once before they restore there. Such
// a start makes more than the database, though: the account PocketBase opens
// its own first screen with, and the files Leafen keeps of its starts.

// restoreFreshTables are the tables whose rows make a folder hold data.
var restoreFreshTables = []string{
	"_superusers", "users", "leafen_workspaces", "leafen_pages", "leafen_files",
	"leafen_ygo_documents", "leafen_ygo_updates", "leafen_ygo_structural_documents", "leafen_ygo_structural_updates",
	"leafen_ygo_structural_quarantine", "leafen_jobs", "leafen_job_effects",
}

// restoreHeldQuery asks whether a table of a Leafen database holds a row of
// anyone's: the account each start without an administrator makes is no one's.
func restoreHeldQuery(table string) string {
	if table == core.CollectionNameSuperusers {
		return `SELECT EXISTS (SELECT 1 FROM "` + table + `" WHERE "email" <> '` + core.DefaultInstallerEmail + `')`
	}
	return `SELECT EXISTS (SELECT 1 FROM "` + table + `")`
}

var errRestoreTargetNotFresh = errors.New("restore target is not fresh: it already holds Leafen data; " +
	"restore into an empty folder (this one is left as it is)")

// refuseRestoreTargetBeforeStart refuses a restore whose folder holds data,
// before the start opens it.
func refuseRestoreTargetBeforeStart(dataDir string) error {
	held, err := restoreTargetHoldsData(dataDir)
	if err != nil {
		return fmt.Errorf("%s: reading what the folder %s holds: %w", errorCodeRestoreFailed, dataDir, err)
	}
	if held {
		return fmt.Errorf("%s: %w", errorCodeRestoreFailed, errRestoreTargetNotFresh)
	}
	if served, err := dataFolderServed(dataDir); err != nil {
		return fmt.Errorf("%s: the data folder %s: %w", errorCodeRestoreFailed, dataDir, err)
	} else if served {
		return fmt.Errorf("%s: %w", errorCodeRestoreFailed, restoreTargetServed(dataDir))
	}
	return nil
}

// restoreTargetServed refuses a folder a server runs on: the restore would take
// the data from under it.
func restoreTargetServed(dataDir string) error {
	return fmt.Errorf("a Leafen server runs on the data folder %s: stop it, then run this again, or restore on that server's first screen; "+
		"nothing was restored", dataDir)
}

// restoreTargetHoldsData reads the folder's database as it is and says
// whether any of restoreFreshTables holds a row.
func restoreTargetHoldsData(dataDir string) (bool, error) {
	path := filepath.Join(dataDir, "data.db")
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	database, err := openDatabaseUnchanged(path)
	if err != nil {
		return false, err
	}
	defer database.Close()
	there := func(table string) (bool, error) {
		var count int
		err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&count)
		return count > 0, err
	}
	// Another program's PocketBase data, whose tables aren't known here, isn't taken for a start's alone.
	leafen, err := there(productMigrationsTable)
	if err != nil {
		return false, err
	}
	for _, table := range restoreFreshTables {
		if exists, err := there(table); err != nil {
			return false, err
		} else if !exists {
			continue
		}
		query := restoreHeldQuery(table)
		if !leafen {
			query = `SELECT EXISTS (SELECT 1 FROM "` + table + `")`
		}
		var held int
		if err := database.QueryRow(query).Scan(&held); err != nil {
			return false, err
		}
		if held == 1 {
			return true, nil
		}
	}
	return false, nil
}
