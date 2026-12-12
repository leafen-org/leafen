package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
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

// restoreFreshTables are the tables whose rows make a folder hold data.
var restoreFreshTables = []string{
	"_superusers", "users", "leafen_workspaces", "leafen_pages", "leafen_files",
	"leafen_ygo_documents", "leafen_ygo_updates", "leafen_ygo_structural_documents", "leafen_ygo_structural_updates",
	"leafen_ygo_structural_quarantine", "leafen_jobs", "leafen_job_effects",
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
	return nil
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
	for _, table := range restoreFreshTables {
		var exists int
		if err := database.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&exists); err != nil {
			return false, err
		}
		if exists == 0 {
			continue
		}
		var held int
		if err := database.QueryRow(`SELECT EXISTS (SELECT 1 FROM "` + table + `")`).Scan(&held); err != nil {
			return false, err
		}
		if held == 1 {
			return true, nil
		}
	}
	return false, nil
}
