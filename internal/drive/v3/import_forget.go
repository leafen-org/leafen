package v3

import (
	"context"
	"database/sql"
	"time"
)

// forgetImports lets go of what no one comes back to: the archives of an
// import ended or untouched for a week, and the record of one put away or
// ended three months ago. What came from where (import_items) stays while
// its folder could still be there or be brought back.
func (api *API) forgetImports(ctx context.Context, now time.Time) error {
	db := api.store.DB()
	week, quarter := now.Add(-uploadKept).UTC().Format(timeLayout), now.Add(-90*24*time.Hour).UTC().Format(timeLayout)
	old, err := idsOf(ctx, db, `SELECT DISTINCT i.id FROM imports i JOIN import_archives a ON a.import_id = i.id JOIN uploads u ON u.id = a.upload_id
		WHERE i.state = 'done' OR i.state IN ('receiving', 'stopped') AND i.updated_time < ?`, week)
	if err != nil {
		return err
	}
	for _, id := range old {
		if err := api.dropArchives(ctx, id); err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `UPDATE imports SET state = 'stopped', reason = 'archivesGone' WHERE id = ? AND state <> 'done'`, id); err != nil {
			return err
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE imports SET state = 'stopped', reason = 'lapsed', door = '' WHERE way = 'list' AND state = 'receiving'
		AND updated_time < ?`, week); err != nil {
		return err
	}
	// What each left out goes first, a turn at a time: one may name thousands.
	// One of an organization's move is kept with it, for its report.
	const ended = `SELECT id FROM imports WHERE state IN ('done', 'stopped') AND migration_id = '' AND updated_time < ?`
	if err := api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, `SELECT seq FROM import_failures WHERE import_id IN (`+ended+`) LIMIT ?`, quarter, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM import_failures WHERE seq IN (SELECT CAST(value AS INTEGER) FROM json_each(?))`)
	}); err != nil {
		return err
	}
	if err := api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, db, ended+` LIMIT ?`, quarter, size)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM imports WHERE id IN (SELECT value FROM json_each(?))`)
	}); err != nil {
		return err
	}
	for table, key := range map[string]string{"import_items": "origin", "import_listed": "named"} {
		if err := api.forgetPlaces(ctx, table, key); err != nil {
			return err
		}
	}
	return nil
}

// forgetPlaces lets go of what a table holds, by its key, of places that are
// gone for good and that no import is to make.
func (api *API) forgetPlaces(ctx context.Context, table, key string) error {
	db := api.store.DB()
	// One look-up a place, however many items each has.
	places, err := idsOf(ctx, db, `WITH RECURSIVE places(place) AS (SELECT MIN(place) FROM `+table+` UNION ALL
		SELECT (SELECT MIN(t.place) FROM `+table+` t WHERE t.place > places.place) FROM places WHERE places.place IS NOT NULL)
		SELECT place FROM places WHERE place IS NOT NULL AND NOT EXISTS (SELECT 1 FROM files f WHERE f.id = place)
			AND NOT EXISTS (SELECT 1 FROM purged_files f WHERE f.id = place) AND NOT EXISTS (SELECT 1 FROM imports i WHERE i.folder_id = place AND i.made = 0)`)
	if err != nil {
		return err
	}
	for _, place := range places {
		if err := api.inWrites(ctx, func(size int) ([]string, error) {
			return idsOf(ctx, db, `SELECT `+key+` FROM `+table+` WHERE place = ? LIMIT ?`, place, size)
		}, func(tx *sql.Tx, ids string) error {
			_, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE place = ? AND `+key+` IN (SELECT value FROM json_each(?))`, place, ids)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
