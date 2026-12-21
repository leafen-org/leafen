package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// The parts of the hourly upkeep (Tend) that let go of what is past its
// time. Each finds what to let go by an index, a few at a time, and lets
// them go in a short write that checks them again, standing aside for
// people between two (pace): however much the drive holds, the hour's
// upkeep does what came due, and never keeps the drive's one connection
// from anyone.

// upkeepTurn and upkeepMost are how many items one write of the upkeep
// takes: the fewest while others wait for the drive, and the most alone.
const (
	upkeepTurn = 50
	upkeepMost = 800
)

// inWrites finds IDs a turn at a time and lets each turn's go in one write,
// until none is found.
func (api *API) inWrites(ctx context.Context, find func(size int) ([]string, error), letGo func(tx *sql.Tx, ids string) error) error {
	db := api.store.DB()
	turns := newPace(ctx, db, &api.requests, upkeepTurn, upkeepMost)
	for first := true; ; first = false {
		if !first {
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
		ids, err := find(turns.size())
		if err != nil || len(ids) == 0 {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err = letGo(tx, listed(ids)); err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return err
		}
	}
}

// runOn runs statements that each take the IDs, as JSON, alone.
func runOn(ctx context.Context, tx *sql.Tx, ids string, statements ...string) error {
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement, ids); err != nil {
			return err
		}
	}
	return nil
}

// purgeDrives removes for good the shared drives deleted more than 25 days
// ago, but for one something of which is kept (keptInDrive), with all they
// held: the items from the deepest up, so no folder goes
// before what is in it, then what was kept of those deleted before, then
// the drive. The drive was kept its 25 days already: what it held goes for
// good, not to be kept again. A hold placed or a rule made meanwhile stops it
// where it is (stillGoes): what is left stays, with the drive.
func (api *API) purgeDrives(ctx context.Context, now time.Time) error {
	db := api.store.DB()
	drives, err := idsOf(ctx, db, `SELECT id FROM drives WHERE deleted_time IS NOT NULL AND deleted_time < ? AND `+notKept("drives.id"),
		now.Add(-driveKept).UTC().Format(timeLayout), now.UTC().Format(timeLayout))
	if err != nil {
		return err
	}
	for _, drive := range drives {
		kept, err := api.keptInDrive(ctx, drive, now)
		if err != nil {
			return err
		}
		if kept {
			continue
		}
		if err := api.inWrites(ctx, func(size int) ([]string, error) {
			return idsOf(ctx, db, `SELECT f.id FROM files f WHERE f.drive_id = ? AND NOT EXISTS (SELECT 1 FROM files c WHERE c.parent_id = f.id)
				LIMIT ?`, drive, size)
		}, func(tx *sql.Tx, ids string) error {
			if err := api.stillGoes(ctx, tx, ids, now); err != nil {
				return err
			}
			return runOn(ctx, tx, ids,
				`INSERT INTO changes (change_type, file_id, removed, time) SELECT 'file', value, 1, '`+Now()+`' FROM json_each(?)`,
				`DELETE FROM files WHERE id IN (SELECT value FROM json_each(?))`)
		}); errors.Is(err, errKeptNow) {
			continue
		} else if err != nil {
			return err
		}
		if err := api.forget(ctx, `SELECT id FROM purged_files WHERE drive_id = ? AND `+notKept("purged_files.id")+` LIMIT ?`, drive, now); err != nil {
			return err
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		// What forget left is kept: the drive stays with it.
		var left bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE drive_id = ?1) OR EXISTS (SELECT 1 FROM purged_files WHERE drive_id = ?1)`,
			drive).Scan(&left); err != nil || left {
			tx.Rollback()
			if err != nil {
				return err
			}
			continue
		}
		if err = runOn(ctx, tx, drive, `DELETE FROM permissions WHERE drive_id = ?`, `DELETE FROM drive_user_state WHERE drive_id = ?`,
			`DELETE FROM drives WHERE id = ?`); err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return err
		}
	}
	return nil
}

// forgetPurged lets go, for good, what was deleted more than 25 days ago,
// but for what is kept (goingOf).
func (api *API) forgetPurged(ctx context.Context, now time.Time) error {
	return api.forget(ctx, `SELECT id FROM purged_files WHERE purged_time < ? AND `+notKept("purged_files.id")+` LIMIT ?`,
		now.Add(-driveKept).UTC().Format(timeLayout), now)
}

// forget lets go of the items kept after they were deleted that a query
// finds, with all that was kept beside them, unless a hold or a retention
// rule keeps them yet. The query takes what it is of, the time now and how
// many to find.
func (api *API) forget(ctx context.Context, query string, of string, now time.Time) error {
	var found []string
	return api.inWrites(ctx, func(size int) (ids []string, err error) {
		found, err = idsOf(ctx, api.store.DB(), query, of, now.UTC().Format(timeLayout), size)
		return found, err
	}, func(tx *sql.Tx, _ string) error {
		going, err := api.goingOf(ctx, tx, found, now)
		if err != nil {
			return err
		}
		ids := listed(going)
		return runOn(ctx, tx, ids, `DELETE FROM purged_revisions WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_permissions WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_rows WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_texts WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM left_places WHERE folder_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_comment_replies WHERE comment_id IN (SELECT id FROM purged_comments WHERE file_id IN (SELECT value FROM json_each(?)))`,
			`DELETE FROM purged_comments WHERE file_id IN (SELECT value FROM json_each(?))`,
			`DELETE FROM purged_files WHERE id IN (SELECT value FROM json_each(?))`)
	})
}

// pruneRevisions lets go of versions no longer kept: those a newer one
// replaced over thirty days ago, and those past the hundred newest, but never
// a file's current version, one kept forever, one with a name or the one
// published to the web. Their bytes
// go with the stored files' clean-up once nothing holds them.
//
// A file is looked at when a version of its may have come due
// (revisions_due): once another version comes, or one is no longer kept
// forever or loses its name, and then when the next of them will.
func (api *API) pruneRevisions(ctx context.Context, now time.Time) error {
	db, at := api.store.DB(), now.UTC().Format(timeLayout)
	cutoff := now.Add(-revisionKept).UTC().Format(timeLayout)
	// Counted from when the server took each version in, in the order it did:
	// a version a client sent with an old modifiedTime is still a new one.
	const replaced = `WITH of(file_id) AS (SELECT value FROM json_each(?1)), kept AS (SELECT r.id, r.file_id, r.keep_forever <> 0 OR r.name <> ''
				OR EXISTS (SELECT 1 FROM published_files p WHERE p.revision_id = r.id AND p.live = 1) AS stays,
			LEAD(r.received_time) OVER (PARTITION BY r.file_id ORDER BY r.received_time, r.rowid) AS replaced,
			ROW_NUMBER() OVER (PARTITION BY r.file_id ORDER BY r.received_time DESC, r.rowid DESC) AS newest
			FROM of JOIN revisions r ON r.file_id = of.file_id) `
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT file_id FROM revisions_due WHERE due_time <= ? ORDER BY due_time LIMIT ?`, at, size)
	}, func(tx *sql.Tx, ids string) error {
		due, err := idsOf(ctx, tx, replaced+`SELECT k.id FROM kept k JOIN files f ON f.id = k.file_id
			WHERE k.stays = 0 AND k.id IS NOT f.head_revision_id AND (k.replaced < ?2 OR k.newest > ?3)`, ids, cutoff, revisionsKept)
		if err != nil {
			return err
		}
		if err := api.dropRevisions(ctx, tx, due, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM revisions_due WHERE file_id IN (SELECT value FROM json_each(?))`, ids); err != nil {
			return err
		}
		// What is left comes due thirty days after it was replaced.
		_, err = tx.ExecContext(ctx, replaced+`INSERT INTO revisions_due (file_id, due_time)
			SELECT k.file_id, strftime('%Y-%m-%dT%H:%M:%fZ', MIN(k.replaced), ?2) FROM kept k JOIN files f ON f.id = k.file_id
			WHERE k.stays = 0 AND k.id IS NOT f.head_revision_id AND k.replaced IS NOT NULL GROUP BY k.file_id`,
			ids, revisionKeptAfter)
		return err
	})
}

// revisionKeptAfter is revisionKept as SQLite adds it to a time, and a
// moment more, as a version goes once it is past it.
var revisionKeptAfter = fmt.Sprintf("+%d seconds", int64(revisionKept/time.Second)+1)

// walkTurn is how many records one read of forgetContents' walk looks at,
// and walkMost how many an hour's does.
const (
	walkTurn = 500
	walkMost = 100_000
)

// forgetContents lets go of the records no version points to any more: a
// content unpointed to a day after it was written, and a piece no content
// holds a day after it was last put; their bytes go with the stored files'
// clean-up once nothing holds them. It walks the records a stretch an hour,
// going on where the hour before stopped (upkeep_walks), so a drive of any
// size is gone round in time and no hour reads all of it.
func (api *API) forgetContents(ctx context.Context, now time.Time) error {
	before := now.Add(-24 * time.Hour).UTC().Format(timeLayout)
	if err := api.walk(ctx, "contents", "id", before, `NOT EXISTS (SELECT 1 FROM revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM purged_revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM vault_revisions r WHERE r.blob = 'c:' || contents.id)
		AND NOT EXISTS (SELECT 1 FROM vault_export_files r WHERE r.blob = 'c:' || contents.id AND r.blob <> '')`); err != nil {
		return err
	}
	return api.walk(ctx, "chunks", "hash", before, `NOT EXISTS (SELECT 1 FROM content_chunks p WHERE p.hash = chunks.hash)`)
}

// walk goes on over a table's records by their key, letting go of those
// written before a time that are unheld.
func (api *API) walk(ctx context.Context, table, key, before, unheld string) error {
	db := api.store.DB()
	var from string
	if err := db.QueryRowContext(ctx, `SELECT at FROM upkeep_walks WHERE name = ?`, table).Scan(&from); err != nil && err != sql.ErrNoRows {
		return err
	}
	turns := newPace(ctx, db, &api.requests, walkTurn, walkTurn)
	for looked := 0; looked < walkMost; looked += walkTurn {
		if looked > 0 {
			if err := turns.next(ctx); err != nil {
				return err
			}
		}
		rows, err := db.QueryContext(ctx, `SELECT `+key+`, created_time < ? AND `+unheld+` FROM `+table+` WHERE `+key+` > ? ORDER BY `+key+` LIMIT ?`,
			before, from, walkTurn)
		if err != nil {
			return err
		}
		var gone []string
		count := 0
		for rows.Next() {
			var due bool
			if err := rows.Scan(&from, &due); err != nil {
				rows.Close()
				return err
			}
			if count++; due && !holding(from) {
				gone = append(gone, from)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(gone) > 0 {
			// Asked again as it goes: one found meanwhile for a new content is held.
			if _, err := db.ExecContext(ctx, `DELETE FROM `+table+` WHERE `+key+` IN (SELECT value FROM json_each(?)) AND created_time < ? AND `+unheld,
				listed(gone), before); err != nil {
				return err
			}
		}
		ended := count < walkTurn
		if ended {
			from = ""
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO upkeep_walks (name, at) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET at = excluded.at`,
			table, from); err != nil {
			return err
		}
		if ended {
			return nil
		}
	}
	return nil
}
