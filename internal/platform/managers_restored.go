package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"leafen.org/leafen/internal/account"
)

// What a restore says to whoever manages an app passed on, and in the app's
// log: that its data, its files or who manages it came back from a backup, and
// whether who manages it is as it was right before (managers_stay.go). Every way
// back is a line of its own, written with the mark of what came back
// (restored_marks.go) or into the copy that came in, and told once the server
// is on. One the server stopped before it told is told at the next start.

// restoredLine is a line of a restore to be written to an app's log, once the
// restore itself wrote none.
type restoredLine struct {
	appID string
	about managedNote
}

// restoredLines are those of what came back at this start: the app's own file,
// the drive's where it keeps files, the server's whole, or platform.db.
func (service *Service) restoredLines(ctx context.Context, marks map[string]restoredMark, fresh map[string]bool) ([]restoredLine, error) {
	apps, err := service.passedOn(ctx)
	if err != nil {
		return nil, err
	}
	lines, files := []restoredLine{}, service.filesUse(ctx)
	for id := range apps {
		app, _, err := service.managedByID(ctx, id)
		if err != nil {
			return nil, err
		}
		keeps := app.here != nil && app.here.manifest.Files != nil
		if app.here == nil {
			keeps = files == nil || files[actorID(id)].Files > 0
		}
		for _, name := range []string{appFilePrefix + app.slug, "", Name, driveService} {
			// Data another server went on with is no backup's: nothing went back.
			if !fresh[name] || marks[name].apart || name == driveService && !keeps || service.settledMark(ctx, app.here, marks[name]) {
				continue
			}
			line := restoredLine{appID: id, about: managedNote{Backup: marks[name].backupStamp(), Untold: true}}
			if name == "" || name == Name {
				line.about.Managers = managersBackup
			}
			lines = append(lines, line)
			break
		}
	}
	return lines, nil
}

// noteRestored writes them. Where the copy that came in was given who manages
// the apps, it has their lines already (managersStay), and they get the moment
// the backup is of.
func noteRestored(ctx context.Context, tx *sql.Tx, marks map[string]restoredMark, fresh map[string]bool, lines []restoredLine) error {
	for _, name := range []string{"", Name} {
		if !fresh[name] {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE app_management_log SET about = json_set(about, '$.backup', ?) WHERE did = ? AND about ->> '$.untold' AND about ->> '$.managers' IN (?, ?)`,
			marks[name].backupStamp(), didRestore, managersStayed, managersUnknown); err != nil {
			return err
		}
	}
	for _, each := range lines {
		said := false
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM app_management_log WHERE app_id = ? AND did = ? AND about ->> '$.untold' AND about ->> '$.managers' IN (?, ?))`,
			each.appID, didRestore, managersStayed, managersUnknown).Scan(&said); err != nil {
			return err
		}
		if each.about.Managers == managersBackup && said {
			continue
		}
		line, err := writeManaged(ctx, tx, each.appID, didRestore, "", each.about)
		if err != nil {
			return err
		}
		if each.about.Managers != managersBackup {
			continue
		}
		// A notice is put once for its line's number, and the log that went may
		// have got further than this one: the numbers go on past any it gave.
		if _, err := tx.ExecContext(ctx, `UPDATE app_management_log SET id = max(id, ?) WHERE id = ?`, appNow().UnixMilli(), line); err != nil {
			return err
		}
	}
	return nil
}

// tellRestoredManaged tells whoever manages each app passed on of the restores
// no one was told of yet. An app that isn't here is the administrators' to take
// back only while the drive has files of it.
func (service *Service) tellRestoredManaged(ctx context.Context) {
	rows, err := service.records().QueryContext(ctx, `SELECT id, app_id, about FROM app_management_log WHERE did = ? AND about ->> '$.untold' ORDER BY id`, didRestore)
	if err != nil {
		panicLog.Error("leafen apps: whoever manages the apps that came back from a backup wasn't told", "service", Name, "error", err)
		return
	}
	type untold struct {
		restoredLine
		id int64
	}
	lines := []untold{}
	for rows.Next() {
		line, about := untold{}, ""
		if err = rows.Scan(&line.id, &line.appID, &about); err != nil {
			break
		}
		if err = json.Unmarshal([]byte(about), &line.about); err != nil {
			break
		}
		lines = append(lines, line)
	}
	err = errors.Join(err, rows.Err(), rows.Close())
	files := service.filesUse(ctx)
	for _, line := range lines {
		people, _, unread := service.managersOf(ctx, line.appID)
		app, here, missed := service.managedByID(ctx, line.appID)
		if !here {
			app.names = line.about.App
		}
		if unread != nil || missed != nil {
			err = errors.Join(err, unread, missed)
			continue
		}
		line.about.Kept = line.about.Kept && (files == nil || files[actorID(line.appID)].Files > 0)
		kind := manageTold[didRestore]
		switch line.about.Managers {
		case managersBackup:
			kind = account.AppManageBackup
			service.notedManagersBack(ctx, app, people)
		case managersUnknown:
			// The administrators hear that no one manages it (lookForNobody).
			service.notedManagersBack(ctx, app, nil)
		}
		if here || line.about.Kept {
			// Of an app the backup hasn't, with no file of it left, there is nothing to manage.
			service.tellManagers(ctx, app, kind, line.id, "", people, line.about)
		}
		line.about.Untold = false
		raw, _ := json.Marshal(line.about)
		// One that isn't written is told again at the next start, and put once.
		_, unwritten := service.records().ExecContext(ctx, `UPDATE app_management_log SET about = ? WHERE id = ?`, string(raw), line.id)
		err = errors.Join(err, unwritten)
	}
	if err != nil {
		panicLog.Error("leafen apps: whoever manages an app that came back from a backup may not have been told", "service", Name, "error", err)
	}
}
