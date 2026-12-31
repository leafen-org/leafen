package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/storedfiles"
)

// A reset's start (server_reset.go). Before the data opens, the reset's part
// of the data folder goes aside, into the restore work's folder its note
// names (applyPendingRestore): the set's SQLite files — the documents' and
// each service's — and the folders of the content they name: the large-file
// folder every service keeps its files' bytes in (internal/storedfiles), and
// the imports, exports and app pages being made. What is the
// server's and this machine's own stays where it is: its keys and
// certificates, its address, its own number, its backups, the request log.
// The data then starts afresh, and before the server answers anyone what
// the reset keeps is carried over from the data gone aside
// (carryOverServerReset): the owner's account, signed in where it was, and
// the server's settings (serverResetKeptTables). A start cut off before that
// begins again from the data aside; one that fails puts it back, as a
// refused restore's does (restore_start_refused.go).

// serverResetAccountID is the form of an account's id.
var serverResetAccountID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// serverResetEntries are the top-level entries of the data folder a reset
// takes aside.
func serverResetEntries() map[string]bool {
	entries := map[string]bool{
		storedfiles.Folder: true, workspaceImportDirectory: true, workspaceImportFormerDirectory: true, workspaceExportDirectory: true, takeLinkDirectory: true,
		// What the app platform keeps beside its apps: their pages and
		// screenshots downloaded, their files gzipped, their endpoints' bodies.
		instanceProductExportDirectory: true, appPagePacksFolder: true, appScreenshotsFolder: true, frameGzipDirName: true, ".app-endpoint-bodies": true,
		// The notes of a service's restore that stopped halfway and of where
		// stored files are go with the data they are about.
		serviceSwitchName: true, storedFilesThereName: true,
	}
	for _, name := range datafiles.Names() {
		for _, entry := range datafiles.Sidecars(name) {
			entries[entry] = true
		}
	}
	return entries
}

// restoreLeftInPlace are the top-level entries of dir a restore's move
// leaves where they are: for a restore, the backups and what belongs to this
// machine; for a reset, everything but its own part.
func restoreLeftInPlace(pending pendingRestore, dir string) ([]string, error) {
	if pending.Kind != restoreKindReset {
		return append([]string{core.LocalBackupsDirName}, restoreStaysPut...), nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	reset := serverResetEntries()
	left := []string{}
	for _, entry := range entries {
		if !reset[entry.Name()] {
			left = append(left, entry.Name())
		}
	}
	return left, nil
}

// resetKeptBack keeps a reset back at its start while a legal hold, put in
// force since it was asked for, is in force in the data. Once some of the data
// went aside, at a start cut off, it goes on: nothing was held as that began.
// Holds that can't be read keep nothing back: the reset's backup, made as it
// was asked for, read them all.
func resetKeptBack(dataDir, keep string, pending pendingRestore) error {
	if pending.Kind != restoreKindReset {
		return nil
	}
	if moved, err := os.ReadDir(keep); err != nil || len(moved) > 0 {
		return err
	}
	if err := assertNoLegalHoldInFolder(context.Background(), dataDir); errors.As(err, new(serverHeldError)) {
		return err
	}
	return nil
}

// clearServerResetLeftovers takes out of the data folder what a reset's
// start cut off before it finished made afresh there: the data it went on
// with is aside, whole, and the start makes it afresh again.
func clearServerResetLeftovers(dataDir string) error {
	removals := []error{}
	for entry := range serverResetEntries() {
		if entry == storedfiles.Folder {
			removals = append(removals, clearStorage(dataDir))
			continue
		}
		if err := os.RemoveAll(filepath.Join(dataDir, entry)); err != nil {
			removals = append(removals, err)
		}
	}
	return errors.Join(removals...)
}

// carryOverServerReset carries what a reset keeps from the data gone aside
// into the fresh data, once the data's files are brought up to this
// program and before anything else runs on them, and has the reset's note say
// so: a start that fails after this puts the data from before back. No
// reset waiting, it does nothing, nor in a command (server_start_work.go).
func carryOverServerReset(app core.App) error {
	if !processServes(app) {
		return nil
	}
	work := restoreWorkDir(app.DataDir())
	pending := pendingRestore{}
	if err := readRestoreFile(filepath.Join(work, restorePendingName), &pending); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("the reset's note can't be read: %w", err)
	}
	if pending.Kind != restoreKindReset || pending.Phase != restorePhaseMovingIn {
		return nil
	}
	if !restoreFolderPattern.MatchString(pending.Keep) {
		return errors.New("the reset's note names a folder it can't")
	}
	before := filepath.Join(work, pending.Keep, dataDatabaseFile)
	if !holdsServerData(filepath.Join(work, pending.Keep)) {
		return errors.New("the data from before the reset isn't there")
	}
	old, err := sql.Open("sqlite", "file:"+before+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer old.Close()
	owner := ""
	if err := old.QueryRow(`SELECT user_id FROM leafen_administrators WHERE server_owner = 1`).Scan(&owner); err != nil {
		return fmt.Errorf("the server's owner before the reset: %w", err)
	}
	if !serverResetAccountID.MatchString(owner) {
		return errors.New("the server's owner before the reset has an id an account can't")
	}
	err = app.RunInTransaction(func(txApp core.App) error {
		for _, kept := range serverResetKeptTables() {
			if err := carryOverServerResetTable(txApp, old, kept, owner); err != nil {
				return fmt.Errorf("carrying %s over the reset: %w", kept.table, err)
			}
		}
		return finishServerResetCarry(txApp, old, owner)
	})
	if err != nil {
		return err
	}
	// The accounts' sign-ins and the server's settings PocketBase holds read
	// again from what came over.
	if err := errors.Join(app.ReloadCachedCollections(), app.ReloadSettings()); err != nil {
		return err
	}
	// Which services are on came over with the settings; the fresh data began with the pages alone.
	if err := openServicesCarriedOver(app); err != nil {
		return err
	}
	return errors.Join(noteDataIn(work, pending), forgetRestoreFailure(work), syncPath(work))
}

// carryOverServerResetTable puts one table's kept rows in the fresh data:
// all of a table of the server's own, its owner's rows of one kept by
// person. The fresh rows it takes the place of go first. Only the columns
// both sides have are carried, so a start on a newer program keeps its new
// columns' defaults.
func carryOverServerResetTable(app core.App, old *sql.DB, kept serverResetTable, owner string) error {
	columns, err := serverResetSharedColumns(app, old, kept.table)
	if err != nil || len(columns) == 0 {
		return err
	}
	if kept.beside != "" {
		if beside, err := serverResetSharedColumns(app, old, kept.beside); err != nil || len(beside) == 0 {
			return err
		}
	}
	// The owner's id, checked as an account's id is made, stands in the
	// conditions as itself.
	conditions := []string{}
	if kept.ownerKey != "" {
		if !slices.Contains(columns, kept.ownerKey) {
			return nil
		}
		conditions = append(conditions, `"`+kept.ownerKey+`" = '`+owner+`'`)
	}
	if kept.condition != "" {
		conditions = append(conditions, strings.ReplaceAll(kept.condition, "$owner", "'"+owner+"'"))
	}
	where := ""
	if len(conditions) > 0 {
		where = ` WHERE ` + strings.Join(conditions, " AND ")
	}
	if _, err := app.DB().NewQuery(`DELETE FROM "` + kept.table + `"` + where).Execute(); err != nil {
		return err
	}
	quoted := make([]string, len(columns))
	// Each value is read as it is stored: a column declared as a date would
	// otherwise come back from the driver as a time, written again in
	// another form. Beside it goes the kind of value it is.
	read := make([]string, 0, 2*len(columns))
	for index, column := range columns {
		quoted[index] = `"` + column + `"`
		read = append(read, `CASE WHEN 1 THEN "`+column+`" END`, `typeof("`+column+`")`)
	}
	rows, err := old.Query(`SELECT ` + strings.Join(read, ", ") + ` FROM "` + kept.table + `"` + where)
	if err != nil {
		return err
	}
	defer rows.Close()
	into := `INSERT INTO "` + kept.table + `" (` + strings.Join(quoted, ", ") + `) VALUES (`
	for rows.Next() {
		values := make([]any, len(read))
		targets := make([]any, len(read))
		for index := range values {
			targets[index] = &values[index]
		}
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		marks, bound := serverResetRowValues(values)
		if _, err := app.DB().NewQuery(into + strings.Join(marks, ", ") + `)`).Bind(bound).Execute(); err != nil {
			return err
		}
	}
	return rows.Err()
}

// serverResetRowValues are the places and values a row read with each
// value's kind beside it (carryOverServerResetTable) is written with. An
// empty BLOB comes from the driver as no value at all and would be bound as
// NULL, which a column that must hold a value refuses, stopping the reset:
// it is written as an empty BLOB itself.
func serverResetRowValues(read []any) ([]string, dbx.Params) {
	marks := make([]string, len(read)/2)
	bound := dbx.Params{}
	for index := range marks {
		value, kind := read[2*index], read[2*index+1]
		if bytes, _ := value.([]byte); kind == "blob" && len(bytes) == 0 {
			marks[index] = `X''`
			continue
		}
		marks[index] = fmt.Sprintf("{:c%d}", index)
		bound[fmt.Sprintf("c%d", index)] = value
	}
	return marks, bound
}

// serverResetSharedColumns are a table's columns both the fresh data and the
// data from before have, none where either lacks the table.
func serverResetSharedColumns(app core.App, old *sql.DB, table string) ([]string, error) {
	fresh := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).Bind(dbx.Params{"table": table}).Column(&fresh); err != nil {
		return nil, err
	}
	rows, err := old.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	held := map[string]bool{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		held[name] = true
	}
	shared := []string{}
	for _, name := range fresh {
		if held[name] {
			shared = append(shared, name)
		}
	}
	return shared, rows.Err()
}

// finishServerResetCarry carries over what isn't a whole row: the accounts'
// sign-in keys PocketBase keeps with the accounts' collection and its own
// settings, which the owner's sign-in and the server's mail read; and makes
// the owner the one who set the server up, as the fresh data has no other.
func finishServerResetCarry(app core.App, old *sql.DB, owner string) error {
	if err := letGoOfCompanyMade(app, owner); err != nil {
		return err
	}
	options := ""
	if err := old.QueryRow(`SELECT options FROM _collections WHERE name = 'users'`).Scan(&options); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{_collections}} SET [[options]] = {:options} WHERE [[name]] = 'users'`).
		Bind(dbx.Params{"options": options}).Execute(); err != nil {
		return err
	}
	settings := ""
	if err := old.QueryRow(`SELECT value FROM _params WHERE id = 'settings'`).Scan(&settings); err == nil {
		if _, err := app.DB().NewQuery(`UPDATE {{_params}} SET [[value]] = {:value} WHERE [[id]] = 'settings'`).
			Bind(dbx.Params{"value": settings}).Execute(); err != nil {
			return err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_server_settings}} SET [[setup_admin_id]] = {:owner} WHERE [[id]] = 'default'`).
		Bind(dbx.Params{"owner": owner}).Execute()
	return err
}
