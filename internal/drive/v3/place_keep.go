package v3

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
)

// What becomes of an app's place: what it takes of the disk, its clearing with
// the app's data, and its files put back when the app's data goes back to an
// earlier time. An app that is removed leaves its place as it is, for the app
// installed again; only clearing its data empties it.

// PlaceUse is what an app's files take, those in its trash apart. GoneFiles
// are how many it deleted for good that the drive has yet: held, or for the
// days they can be brought back.
type PlaceUse struct {
	Files, Bytes           int64
	TrashFiles, TrashBytes int64
	GoneFiles              int64
}

// PlaceUses is what each app's place takes, by the app's ID.
func (api *API) PlaceUses(ctx context.Context) (map[string]PlaceUse, error) {
	rows, err := api.store.DB().QueryContext(ctx, `SELECT d.app_id,
		COUNT(CASE WHEN f.trashed = 0 THEN 1 END), COALESCE(SUM(CASE WHEN f.trashed = 0 THEN COALESCE(f.size, 0) + f.kept_bytes END), 0),
		COUNT(CASE WHEN f.trashed = 1 THEN 1 END), COALESCE(SUM(CASE WHEN f.trashed = 1 THEN COALESCE(f.size, 0) + f.kept_bytes END), 0),
		(SELECT COUNT(*) FROM purged_files p WHERE p.drive_id = d.id AND p.mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`'))
		FROM drives d LEFT JOIN files f ON f.drive_id = d.id AND f.mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`')
		WHERE d.app_id IS NOT NULL GROUP BY d.app_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	uses := map[string]PlaceUse{}
	for rows.Next() {
		var app string
		var use PlaceUse
		if err := rows.Scan(&app, &use.Files, &use.Bytes, &use.TrashFiles, &use.TrashBytes, &use.GoneFiles); err != nil {
			return nil, err
		}
		uses[app] = use
	}
	return uses, rows.Err()
}

// GuestBytes is what the files guests sent an app take, its trash counted:
// what the app's own bound on them is held to. One the app didn't take in its
// day is on its way out (forgetWaiting) and counts no more, however long that
// takes.
func (api *API) GuestBytes(ctx context.Context, appID string) (bytes int64, err error) {
	err = api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(SUM(COALESCE(f.size, 0) + f.kept_bytes), 0) FROM drives d
		JOIN files f ON f.drive_id = d.id JOIN place_files w ON w.file_id = f.id
		WHERE d.app_id = ? AND w.visit <> '' AND (w.waiting = 0 OR w.created_time >= ?)`, appID, waitedOut(time.Now())).Scan(&bytes)
	return bytes, err
}

// ClearPlace deletes all an app keeps in its place, with its trash, at once
// and for good: none of it waits the days what is deleted waits to be brought
// back. What a legal matter's hold or a retention rule keeps stays, out of the
// place, where the administrators' matters find it; kept is how many files that
// is. The place stays, empty. Asked again, it goes on where it stopped.
func (api *API) ClearPlace(ctx context.Context, appID string) (kept int, err error) {
	db := api.store.DB()
	place, _, err := api.placeAt(ctx, db, appID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	by := appSystem(appID)
	// What someone sent and the app never took is no file of its place yet.
	if err := api.dropWaiting(ctx, `d.id = ?`, place); err != nil {
		return 0, err
	}
	if err := api.dropUploads(ctx, `user_id = ? OR substr(user_id, 1, length(?)) = ?`, AppAccount(appID), sentBy(appID, ""), sentBy(appID, "")); err != nil {
		return 0, err
	}
	if err := api.removeInTurns(ctx, by, `SELECT id FROM files WHERE parent_id = ?`, place); err != nil {
		return 0, err
	}
	now := time.Now()
	if err := api.forget(ctx, `SELECT id FROM purged_files WHERE drive_id = ? AND `+notKept("purged_files.id")+` LIMIT ?`, place, now); err != nil {
		return 0, err
	}
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM purged_files WHERE drive_id = ? AND mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`')`,
		place).Scan(&kept)
	return kept, err
}

// appSystem is the drive acting on an app's place for the app, by no request.
func appSystem(appID string) member {
	return member{Identity: account.Identity{UserID: AppAccount(appID)}, run: &AppRun{App: account.App{ID: appID}}}
}

// RestorePlace puts back what an app deleted in its place since a time, as far
// as the drive still has it: when the app's own data goes back to that time,
// its files are where it knows them. What it put in the trash since comes out
// of it, and what went for good since comes back while it is kept. What it had
// put in the trash before stays there. It answers how many items came back.
func (api *API) RestorePlace(ctx context.Context, appID string, since time.Time) (int, error) {
	db := api.store.DB()
	place, _, err := api.placeAt(ctx, db, appID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	from, by := since.UTC().Format(timeLayout), appSystem(appID)
	restored, err := restoreInTurns(ctx, db, &api.requests, `SELECT id, COALESCE(parent_id, '') FROM purged_files WHERE drive_id = ? AND purged_time >= ?
		AND (trashed = 0 OR trashed_time >= ?) ORDER BY purged_time, purge_root, purge_depth`, place, from, from)
	if err != nil {
		return restored, err
	}
	trashed, err := idsOf(ctx, db, `SELECT id FROM files WHERE drive_id = ? AND trashed = 1 AND explicitly_trashed = 1 AND trashed_time >= ? ORDER BY trashed_time DESC`,
		place, from)
	if err != nil {
		return restored, err
	}
	turns := newPace(ctx, db, &api.requests, 1, 1)
	for at, id := range trashed {
		if at > 0 {
			if err := turns.next(ctx); err != nil {
				return restored, err
			}
		}
		if err := api.untrashInPlace(ctx, by, id); err != nil {
			return restored, err
		}
		restored++
	}
	api.indexSoon()
	return restored, nil
}

func (api *API) untrashInPlace(ctx context.Context, by member, id string) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	item, err := loadFile(ctx, tx, by, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := api.untrash(ctx, tx, by, item, "organizer"); err != nil {
		return err
	}
	return tx.Commit()
}

// forgetWaiting lets go of what people sent apps that no app took in a day,
// and of what they began to send then and never finished.
func (api *API) forgetWaiting(ctx context.Context, now time.Time) error {
	if api.workHeld() {
		return nil
	}
	if err := api.dropUntaken(ctx, now, ``); err != nil {
		return err
	}
	return api.dropUploads(ctx, `created_time < ? AND substr(user_id, 1, length(?)) = ? AND instr(user_id, ?) > 0`, waitedOut(now), appAccountPrefix, appAccountPrefix, sentMark)
}

// ForgetGuestFiles lets go of what people with no account sent apps that no
// app took in a day. The platform asks for it on its own time: a drive no one
// opens keeps its trash (Tend), but a stranger's files are no one's there, and
// the disk they take is what the app's bound on them is for.
func (api *API) ForgetGuestFiles(ctx context.Context, now time.Time) error {
	if api.workHeld() {
		return nil
	}
	return api.dropUntaken(ctx, now, ` AND w.visit <> ''`)
}

// workHeld says the server's work is another's now (account.Checks.WorkHeld):
// what waits here may have been taken there.
func (api *API) workHeld() bool { return api.checks.WorkHeld != nil && api.checks.WorkHeld() }

// waitedOut is when what waits since before it has had its day.
func waitedOut(now time.Time) string { return now.Add(-waitsFor).UTC().Format(timeLayout) }

// dropUntaken lets go of what waited its day out for each app that could have
// taken it (AppPeople.Takes), of the files a further condition names.
func (api *API) dropUntaken(ctx context.Context, now time.Time, whose string) error {
	old := waitedOut(now)
	apps, err := idsOf(ctx, api.store.DB(), `SELECT DISTINCT d.app_id FROM place_files w JOIN files f ON f.id = w.file_id JOIN drives d ON d.id = f.drive_id
		WHERE w.waiting = 1 AND w.created_time < ?`+whose, old)
	if err != nil {
		return err
	}
	for _, app := range apps {
		if api.appPeople.Takes != nil && !api.appPeople.Takes(app) {
			continue
		}
		if err := api.dropWaiting(ctx, `d.app_id = ? AND w.created_time < ?`+whose, app, old); err != nil {
			return err
		}
	}
	return nil
}

// dropWaiting lets go of what waits in apps' places, as a condition names it:
// it was no app's yet, and nothing of it is kept. The app may take one between
// its being found and its going: what it took then is its own, and stays, so
// what goes is what still waits as the write holds the drive.
func (api *API) dropWaiting(ctx context.Context, condition string, of ...any) error {
	db, waits := api.store.DB(), `SELECT w.file_id FROM place_files w JOIN files f ON f.id = w.file_id JOIN drives d ON d.id = f.drive_id
			WHERE w.waiting = 1 AND `+condition
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, waits+` LIMIT ?`, append(slices.Clone(of), size)...)
	}, func(tx *sql.Tx, found string) error {
		still, err := idsOf(ctx, tx, waits+` AND w.file_id IN (SELECT value FROM json_each(?))`, append(slices.Clone(of), found)...)
		if err != nil {
			return err
		}
		return runOn(ctx, tx, listed(still), `INSERT INTO changes (change_type, file_id, removed, time) SELECT 'file', value, 1, '`+Now()+`' FROM json_each(?)`,
			`DELETE FROM files WHERE id IN (SELECT value FROM json_each(?))`)
	})
}
