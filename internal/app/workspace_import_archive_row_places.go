package app

import (
	"database/sql"
	"errors"
)

// A restored database's rows come back under IDs of their own, and the rows
// one change makes through the API or an agent share the time they were made
// (notion_database_row_pages_create.go): a view that shows the newest first
// tells those by their IDs (databaseNaturalOrder), so they came back in
// another order in every restore (2026-12-30: "one, two" made at once, a
// moment after a new table was, stood "two, one" in the workspace the file
// was brought into). So each such row takes a place of its own among its
// database's, a millisecond before the row it followed, as the rows of one
// change made on a screen do (database_row_made_order.go); when it was made
// stays as the archive says. A workspace moved whole keeps its IDs, and its
// rows their places.

// ensureWorkspaceImportArchiveRowPlaces keeps, beside a staged archive, the
// places of the rows whose isn't when they were made, once: the table is
// there when it was done.
func ensureWorkspaceImportArchiveRowPlaces(db *sql.DB) error {
	done, err := workspaceImportArchiveRowPlacesKnown(db)
	if err != nil || done {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return workspaceImportStorageError(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE row_places (source_id TEXT PRIMARY KEY NOT NULL, place INTEGER NOT NULL)`); err != nil {
		return workspaceImportStorageError(err)
	}
	if _, err := tx.Exec(`
		INSERT INTO row_places (source_id, place)
		SELECT source_id, place FROM (
			SELECT source_id, made, MIN(made + rank) OVER (
				PARTITION BY source ORDER BY rank ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW
			) - rank AS place
			FROM (
				SELECT source_id, source, made, ROW_NUMBER() OVER (PARTITION BY source ORDER BY made DESC, source_id) AS rank
				FROM (
					SELECT entities.source_id, json_extract(entities.value_json, '$.dataSourceId') AS source,
						CAST(json_extract(entities.value_json, '$.createdAt') AS INTEGER) AS made
					FROM entities JOIN mappings ON mappings.kind = entities.kind AND mappings.source_id = entities.source_id
						AND mappings.target_id != entities.source_id
					WHERE entities.kind = ?
				) WHERE made > 0
			)
		) WHERE place != made
	`, workspaceExportItemRow); err != nil {
		return workspaceImportStorageError(err)
	}
	if err := tx.Commit(); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

func workspaceImportArchiveRowPlacesKnown(db *sql.DB) (bool, error) {
	var known bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'row_places')`).Scan(&known); err != nil {
		return false, workspaceImportStorageError(err)
	}
	return known, nil
}

// workspaceImportArchiveRowPlace is a row's place where it isn't when the row
// was made, else 0.
func workspaceImportArchiveRowPlace(db *sql.DB, sourceID string) (int64, error) {
	var place int64
	err := db.QueryRow(`SELECT place FROM row_places WHERE source_id = ?`, sourceID).Scan(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, workspaceImportStorageError(err)
	}
	return place, nil
}
