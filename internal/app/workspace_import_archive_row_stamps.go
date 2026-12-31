package app

import (
	"cmp"
	"database/sql"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page keeps, as a page does, who made and last changed it and
// when: a Leafen archive's row line carries them (createdBy, lastEditedBy,
// createdAt and updatedAt), and the import gives them to the restored page
// with its look, people as a page's are (workspace_import_archive_page_maker.go).
// A database page's "Created by", "Last edited by", "Created time" and "Last
// edited time" then read as they did, where the archive's rows all came in
// made and last changed by the person importing, at the import's time
// (2026-12-02: a moved database's rows, made and changed by paired people,
// all read as made by the person who moved it). The import writing the page's
// body after is no change to it, and keeps them. The row keeps when it was
// made too, as every other place that makes one writes both times: a version
// of the page holding the database shows the rows made by then, and restoring
// it takes away those made after — every row a file or a move had brought.

// workspaceImportStagedRowStamps are who made and last changed a database
// page, and when, in milliseconds (0: none carried).
type workspaceImportStagedRowStamps struct {
	workspaceImportArchiveAuthors
	CreatedAt int64 `json:"createdAt,omitempty"`
	UpdatedAt int64 `json:"updatedAt,omitempty"`
	// Place is where it stands among its database's rows in the order they
	// were made, where that isn't when it was
	// (workspace_import_archive_row_places.go).
	Place int64 `json:"place,omitempty"`
}

// workspaceImportArchiveRowRecord reads a row line's page record: its
// reactions' people, its look, and who made and last changed it, and when.
func workspaceImportArchiveRowRecord(db *sql.DB, value archiveRowValue) (workspaceImportStagedPageLook, *workspaceImportStagedRowStamps, error) {
	if err := workspaceImportArchiveReactions(db, value.Reactions); err != nil {
		return workspaceImportStagedPageLook{}, nil, err
	}
	look, err := workspaceImportArchivePageLook(db, value.archivePageLookValue)
	if err != nil {
		return workspaceImportStagedPageLook{}, nil, err
	}
	authors, err := workspaceImportArchiveKeptAuthorsOf(db, value.CreatedBy, value.LastEditedBy, value.archiveKeptAuthors)
	if err != nil {
		return workspaceImportStagedPageLook{}, nil, err
	}
	// A time to come, or none, isn't kept; a last edit is never before it
	// was made.
	latest := time.Now().Add(time.Minute).UnixMilli()
	stamps := &workspaceImportStagedRowStamps{workspaceImportArchiveAuthors: authors}
	if value.CreatedAt > 0 && value.CreatedAt <= latest {
		stamps.CreatedAt = value.CreatedAt
		if stamps.Place, err = workspaceImportArchiveRowPlace(db, value.ID); err != nil {
			return workspaceImportStagedPageLook{}, nil, err
		}
	}
	if value.UpdatedAt > 0 && value.UpdatedAt <= latest {
		stamps.UpdatedAt = max(value.UpdatedAt, stamps.CreatedAt)
	}
	if *stamps == (workspaceImportStagedRowStamps{}) {
		stamps = nil
	}
	return look, stamps, nil
}

// workspaceImportRowRecordTime is a database page's time, {:updated} or
// {:created} in milliseconds, as its page record keeps a time.
func workspaceImportRowRecordTime(param string) string {
	return `strftime('%Y-%m-%d %H:%M:%fZ', {:` + param + `} / 1000.0, 'unixepoch')`
}

// applyWorkspaceImportRowStamps gives a restored database page who made and
// last changed it, and when, as its archive carried them.
func applyWorkspaceImportRowStamps(app core.App, workspaceID, rowID string, stamps *workspaceImportStagedRowStamps) error {
	if stamps == nil {
		return nil
	}
	// The row first: a change of it copies its own last change, the import's,
	// onto its page and page record (leafen_database_row_page_update,
	// leafen_database_row_page_record_update), which take theirs after.
	if stamps.CreatedAt > 0 {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_database_rows}} SET [[created]] = {:created} WHERE [[id]] = {:rowId} AND [[workspace_id]] = {:workspaceId}
		`).Bind(dbx.Params{"created": cmp.Or(stamps.Place, stamps.CreatedAt), "rowId": rowID, "workspaceId": workspaceID}).Execute(); err != nil {
			return err
		}
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_pages}} SET
			[[created_by]] = CASE WHEN {:createdBy} != '' THEN {:createdBy} ELSE [[created_by]] END,
			[[last_edited_by]] = CASE WHEN {:editedBy} != '' THEN {:editedBy} ELSE [[last_edited_by]] END,
			[[updated]] = CASE WHEN {:updated} > 0 THEN ` + workspaceImportRowRecordTime("updated") + ` ELSE [[updated]] END,
			[[created]] = CASE WHEN {:created} > 0 THEN ` + workspaceImportRowRecordTime("created") + ` ELSE [[created]] END
		WHERE [[id]] = {:rowId} AND [[workspace]] = {:workspaceId}
	`).Bind(dbx.Params{
		"createdBy": stamps.CreatedBy, "editedBy": stamps.EditedBy, "updated": stamps.UpdatedAt, "created": stamps.CreatedAt,
		"rowId": rowID, "workspaceId": workspaceID,
	}).Execute(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_row_pages}} SET
			[[created]] = CASE WHEN {:created} > 0 THEN {:created} ELSE [[created]] END,
			[[updated]] = CASE WHEN {:updated} > 0 THEN {:updated} ELSE [[updated]] END
		WHERE [[row_id]] = {:rowId} AND [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{
		"created": stamps.CreatedAt, "updated": stamps.UpdatedAt, "rowId": rowID, "workspaceId": workspaceID,
	}).Execute(); err != nil {
		return err
	}
	return keepWorkspaceImportStandIns(app, rowID, workspaceID, stamps.workspaceImportArchiveAuthors, stamps.UpdatedAt)
}

// keepWorkspaceImportRowStamps writes part of an imported page; a database
// page keeps who last changed it, and when, as they stood.
func keepWorkspaceImportRowStamps(app core.App, pageID string, write func() error) error {
	kept := struct {
		EditedBy string `db:"last_edited_by"`
		Edited   string `db:"edited"`
		Updated  int64  `db:"updated"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[record]].[[last_edited_by]], [[record]].[[updated]] AS [[edited]], [[body]].[[updated]]
		FROM {{leafen_pages}} AS [[record]]
		JOIN {{leafen_database_row_pages}} AS [[body]] ON [[body]].[[row_id]] = [[record]].[[id]]
		WHERE [[record]].[[id]] = {:rowId} AND [[record]].[[data_source_id]] != ''
	`).Bind(dbx.Params{"rowId": pageID}).One(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return write()
	}
	if err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_pages}} SET [[last_edited_by]] = {:editedBy}, [[updated]] = {:edited}
		WHERE [[id]] = {:rowId}`).
		Bind(dbx.Params{"editedBy": kept.EditedBy, "edited": kept.Edited, "rowId": pageID}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_database_row_pages}} SET [[updated]] = {:updated} WHERE [[row_id]] = {:rowId}`).
		Bind(dbx.Params{"updated": kept.Updated, "rowId": pageID}).Execute()
	return err
}
