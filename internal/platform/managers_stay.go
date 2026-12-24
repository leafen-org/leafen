package platform

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"os"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// Who manages each app is as it was right before a restore, not as the backup
// has it: an app passed on since the backup was made stays with whoever it was
// passed on to, one taken back since stays the administrators', and someone who
// manages it no more doesn't again. A restore that let go of it showed the
// server's administrators the files of an app they had passed on, those put in
// since too, with nothing written down.
//
// It is one rule in one place, whatever brings the data back: platform.db by
// itself, the server's whole, or the data from before a restore that is undone.
// The copy of platform.db that is about to come in is given it while it lies
// beside the one in place, neither of them open (datafiles.Stay). An app's own
// file and the drive's say nothing of who manages it.
//
// The marks of what came back before (restored_marks) stay with it: gone back
// too, an app's data restored since the backup was as newly restored again, and
// what the app had deleted in the drive meanwhile was put back once more.
//
// So does what is still to be done to apps' files where the drive's data stays
// where it is (settingFilesLeft): an app's files deleted since the backup were
// to be deleted once more, and with them those the app put in since.
//
// A platform.db that is damaged says none of it. The server's audit log says
// which apps were passed on since the backup, though not to whom
// (managers_noted.go). Where nothing in place says it — a server the backup is
// restored on anew, an app this one was never told of — the backup's is what
// there is, and is said to be (noteRestored). A replica taken over is no backup:
// the last that was set stays.

// What a restored line says of who manages the app since.
const (
	managersStayed  = "stayed"  // as they were right before the restore
	managersBackup  = "backup"  // as the backup has it
	managersUnknown = "unknown" // someone the backup doesn't know of, so no one until it is passed on or taken back
)

// managersStay writes who manages each app, the log of it and the marks, as the
// platform.db at now has them, into the copy at coming, and a line of the restore
// to each app that is passed on, or was as the backup has it. The lines wait to
// be told until the server is on (tellRestoredManaged).
func managersStay(ctx context.Context, now, coming string, staying datafiles.Staying) error {
	names, held, err := managedIn(ctx, now, staying.Alone)
	lost := errors.Is(err, os.ErrNotExist) || datafiles.DamageError(err)
	if err != nil && !lost {
		return err
	}
	if lost {
		log.Printf("leafen: platform.db can't be read, so who manages the apps goes by the backup, and by the audit log for those passed on since: %v", err)
	}
	noted := []datafiles.Noted{}
	// A replica being taken over is the later one, but for what this server set after it.
	if !staying.Later && staying.Noted != nil {
		if noted, err = staying.Noted(ctx, string(account.AppManagers)); err != nil {
			return err
		}
	}
	switch {
	case held && !lost:
		return inComing(ctx, coming, func(db *sql.DB) error { return giveManagers(ctx, db, now, names, noted, staying) })
	case staying.Later || len(noted) == 0 && !staying.Alone:
		return nil
	}
	return inComing(ctx, coming, func(db *sql.DB) error { return notedManagers(ctx, db, noted, staying) })
}

// inComing has write use the copy of platform.db about to come in, brought up
// to this program's step; one that doesn't open as a database stays as it is.
func inComing(ctx context.Context, coming string, write func(*sql.DB) error) error {
	// Nothing is left beside it: it moves by its name alone.
	db, err := sql.Open("sqlite", "file:"+coming+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(DELETE)&_pragma=synchronous(FULL)&_pragma=temp_store(MEMORY)"+
		"&_pragma=foreign_keys(1)&_pragma=secure_delete(1)&_txlock=immediate")
	if err != nil {
		return err
	}
	// The file in place may be attached to the one connection there is.
	db.SetMaxOpenConns(1)
	if err := db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(new(int)); datafiles.DamageError(err) {
		log.Printf("leafen: the backup's platform.db doesn't open, so the apps are under maintenance until it is restored from another: %v", err)
		return db.Close()
	}
	if err := takeOwnSteps(ctx, db); err != nil {
		return errors.Join(err, db.Close())
	}
	return errors.Join(write(db), db.Close())
}

// managedIn says whether the platform.db at a path has anything that stays, and
// what each app it has is called; nothing of one from before the platform kept
// any. What is to be done to apps' files does where it comes back alone, none
// of it included. An error of a damaged one is DamageError's.
func managedIn(ctx context.Context, path string, alone bool) (names map[string]map[string]string, held bool, err error) {
	if _, err := os.Stat(path); err != nil {
		return nil, false, err
	}
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, false, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	tables := 0
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name IN ('app_management', 'app_managers', 'app_management_log', 'restored_marks')`).
		Scan(&tables); err != nil || tables < 4 {
		return nil, false, err
	}
	// All of the four is read once here, where a damaged page is told from what the copy has.
	read, rows := 0, 0
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(set_at || set_by) FROM app_management NOT INDEXED) + (SELECT count(set_at || user_id) FROM app_managers NOT INDEXED)
		+ (SELECT count(about || at) FROM app_management_log NOT INDEXED) + (SELECT count(mark || at) FROM restored_marks NOT INDEXED),
		(SELECT count(*) FROM app_management) + (SELECT count(*) FROM restored_marks)`).Scan(&read, &rows); err != nil || rows == 0 && !alone {
		return nil, false, err
	}
	names, err = appNamesIn(ctx, db)
	if datafiles.DamageError(err) {
		// The names alone: an app the backup hasn't goes by its place's.
		err = nil
	}
	return names, true, err
}

// appNamesIn are the names of the apps a platform.db has, installed or removed
// with their data kept, by their manifests' ids.
func appNamesIn(ctx context.Context, db *sql.DB) (map[string]map[string]string, error) {
	names := map[string]map[string]string{}
	rows, err := db.QueryContext(ctx, `SELECT app_id, manifest -> '$.name' FROM apps UNION ALL SELECT app_id, name FROM removed_apps`)
	if err != nil {
		return names, err
	}
	defer rows.Close()
	for rows.Next() {
		id, raw, named := "", "", map[string]string{}
		if err := rows.Scan(&id, &raw); err != nil {
			return names, err
		}
		// dropped read: a name only
		_ = json.Unmarshal([]byte(raw), &named)
		names[id] = named
	}
	return names, rows.Err()
}

// staysSQL are what has a copy of platform.db hold what the one attached as
// held says of the apps in stays, all of each app's, its log whole, and the
// marks. A line of another app's that has the number of one that comes in, as in
// another server's backup, goes after them all.
var staysSQL = []string{
	`DELETE FROM app_managers WHERE app_id IN (SELECT app_id FROM temp.stays)`,
	`DELETE FROM app_management WHERE app_id IN (SELECT app_id FROM temp.stays)`,
	`DELETE FROM app_management_log WHERE app_id IN (SELECT app_id FROM temp.stays)`,
	`UPDATE app_management_log SET id = id + (SELECT max(id) FROM (SELECT id FROM main.app_management_log UNION ALL SELECT id FROM held.app_management_log))
		WHERE EXISTS (SELECT 1 FROM main.app_management_log one JOIN held.app_management_log other USING (id) WHERE other.app_id IN (SELECT app_id FROM temp.stays))`,
	`INSERT INTO app_management (app_id, handed, set_by, set_at) SELECT app_id, handed, set_by, set_at FROM held.app_management WHERE app_id IN (SELECT app_id FROM temp.stays)`,
	`INSERT INTO app_managers (app_id, user_id, set_by, set_at) SELECT app_id, user_id, set_by, set_at FROM held.app_managers WHERE app_id IN (SELECT app_id FROM temp.stays)`,
	`INSERT INTO app_management_log (id, app_id, did, about, user_id, at) SELECT id, app_id, did, about, user_id, at FROM held.app_management_log
		WHERE app_id IN (SELECT app_id FROM temp.stays) ORDER BY id`,
	`INSERT OR REPLACE INTO restored_marks (service, mark, backup_at, at) SELECT service, mark, backup_at, at FROM held.restored_marks`,
}

// giveManagers is managersStay on the copy, open in db, whose apps may be fewer
// than those named in names.
func giveManagers(ctx context.Context, db *sql.DB, now string, names map[string]map[string]string, noted []datafiles.Noted, staying datafiles.Staying) error {
	if _, err := db.ExecContext(ctx, `ATTACH ? AS held`, now); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// was is an app the backup has passed on, or one this was done for before a
	// stop, whose line goes with the rest of its log and is written again.
	if _, err := tx.ExecContext(ctx, `CREATE TEMP TABLE stays AS SELECT held.app_id, coalesce(backup.handed, 0)
			OR EXISTS (SELECT 1 FROM main.app_management_log line WHERE line.app_id = held.app_id AND did = ? AND about ->> '$.untold') AS was
		FROM held.app_management held LEFT JOIN main.app_management backup USING (app_id) WHERE ? = 0 OR held.set_at > coalesce(backup.set_at, '')`, didRestore, staying.Later); err != nil {
		return err
	}
	for _, statement := range staysSQL {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if staying.Alone {
		if _, err := tx.ExecContext(ctx, `DELETE FROM platform_settings WHERE key = ?1; INSERT INTO platform_settings SELECT * FROM held.platform_settings WHERE key = ?1`, settingFilesLeft); err != nil {
			return err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT app_id FROM temp.stays JOIN app_management USING (app_id) WHERE handed = 1 OR was = 1`)
	if err != nil {
		return err
	}
	lines := map[string]string{}
	for rows.Next() {
		id := ""
		if err := rows.Scan(&id); err != nil {
			return errors.Join(err, rows.Close())
		}
		lines[id] = managersStayed
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	// An app the log has lines of and the file in place says nothing of: one was made anew where it was lost.
	if err := noteManagers(ctx, tx, noted, lines, names, `EXISTS (SELECT 1 FROM temp.stays WHERE app_id = ?)`); err != nil {
		return err
	}
	if err := sayRestored(ctx, tx, lines, names); err != nil {
		return err
	}
	return tx.Commit()
}

// sayRestored writes the restore's line of each app in lines, of who manages it
// since, to be told once the server is on. names are those of apps the copy may
// not have.
func sayRestored(ctx context.Context, tx *sql.Tx, lines map[string]string, names map[string]map[string]string) error {
	for id, managers := range lines {
		line := managedNote{Managers: managers, Untold: true}
		// Its files may be in the drive yet, which aren't the administrators' to see (managedGone).
		if err := tx.QueryRowContext(ctx, `SELECT handed = 1 AND NOT EXISTS (SELECT 1 FROM apps WHERE app_id = ?1) AND NOT EXISTS (SELECT 1 FROM removed_apps WHERE app_id = ?1)
			FROM app_management WHERE app_id = ?1`, id).Scan(&line.Kept); err != nil {
			return err
		}
		if line.Kept {
			var err error
			if line.App = names[id]; line.App == nil {
				// It wasn't here before either: a line from when it went says its name.
				if line.App, err = goneNames(ctx, tx, id); err != nil {
					return err
				}
			}
		}
		if _, err := writeManaged(ctx, tx, id, didRestore, "", line); err != nil {
			return err
		}
	}
	return nil
}

// goneNames are the names of an app that isn't here, as the last line that has them does.
func goneNames(ctx context.Context, tx *sql.Tx, id string) (map[string]string, error) {
	raw, names := "", map[string]string{}
	err := tx.QueryRowContext(ctx, `SELECT about -> '$.app' FROM app_management_log WHERE app_id = ? AND did IN (?, ?) AND about -> '$.app' IS NOT NULL ORDER BY id DESC LIMIT 1`,
		id, didEmpty, didRestore).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return names, nil
	}
	return names, errors.Join(err, json.Unmarshal([]byte(cmp.Or(raw, "{}")), &names))
}
