package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database the trash listed that was restored elsewhere since — in another
// tab, by another person, by an agent — isn't in the trash when the trash
// acts on it, as one deleted for good meanwhile isn't: both read as not
// found. The trash's actions tell them apart by where the database is now.
// Asked to restore it again, the trash is answered with where it is, as its
// restore answers, told so (alreadyBack), and opens it there, as a page
// restored elsewhere opens; asked to delete it for good, it is refused as
// restored meanwhile, and the database stays. One deleted for good stays not
// found.

// deletedDatabaseBackSince is where a database the trash names by `id` is
// now, back out of the trash on a page of the workspace the person may
// change: its block on that page, or, for a data source its database kept in
// the trash where it stands, that database, opened at the source's first view.
// On its way from one page to another it is on neither for a moment, and is
// where it goes: read as gone for good then, it was refused.
func deletedDatabaseBackSince(app core.App, userID, workspaceID, id string) (deletedDatabaseRestored, bool, error) {
	place := struct {
		PageID   string `db:"page_id"`
		BlockID  string `db:"block_id"`
		SourceID string `db:"source_id"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[page_id]], [[id]] AS [[block_id]], '' AS [[source_id]] FROM {{leafen_blocks}}
		WHERE [[id]] = {:id} AND [[type]] = {:type}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_block_trash_tombstones}} WHERE [[root_block_id]] = {:id})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} WHERE [[root_block_id]] = {:id})
		UNION ALL
		SELECT [[container]].[[page_id]], [[container]].[[id]], [[member]].[[data_source_id]]
		FROM {{leafen_database_container_sources}} AS [[member]]
		JOIN {{leafen_database_containers}} AS [[container]] ON [[container]].[[id]] = [[member]].[[container_id]]
		WHERE [[member]].[[data_source_id]] = {:id} AND [[container]].[[workspace_id]] = {:workspaceId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_data_source_trash_in_place}} WHERE [[data_source_id]] = {:id})
		UNION ALL
		SELECT [[move]].[[destination_page_id]], [[item]].[[block_id]], '' FROM {{leafen_block_move_jobs}} AS [[move]]
		JOIN {{leafen_jobs}} AS [[base]] ON [[base]].[[id]] = [[move]].[[job_id]] AND [[base]].[[status]] = 'queued'
		JOIN {{leafen_block_move_items}} AS [[item]] ON [[item]].[[job_id]] = [[move]].[[job_id]] AND [[item]].[[block_id]] = {:id}
		WHERE [[move]].[[workspace_id]] = {:workspaceId} AND [[move]].[[operation]] = 'move' AND [[move]].[[phase]] NOT IN ('completed', 'failed')
		LIMIT 1
	`).Bind(dbx.Params{"id": id, "type": graphBlockTypeInlineDatabase, "workspaceId": workspaceID}).One(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return deletedDatabaseRestored{}, false, nil
	}
	if err != nil {
		return deletedDatabaseRestored{}, false, err
	}
	authorization, err := authorizePageBody(app, userID, place.PageID, permissionWorkspaceWrite)
	if isPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) || errors.Is(err, errDatabaseRowPageNotFound) {
		return deletedDatabaseRestored{}, false, nil
	}
	if err != nil {
		return deletedDatabaseRestored{}, false, err
	}
	if authorization.Workspace.WorkspaceID != workspaceID || authorization.Page.GetBool("in_trash") {
		return deletedDatabaseRestored{}, false, nil
	}
	back := deletedDatabaseRestored{PageID: place.PageID, BlockID: place.BlockID, AlreadyBack: true}
	if place.SourceID != "" {
		// dropped read: where the database opens only; unread, it opens at its database
		if view, err := firstViewOfSourceIn(app, place.BlockID, place.SourceID); err == nil {
			back.ViewID = view
		}
	}
	return back, true, nil
}

// deletedDatabaseNotThereNow is err, a database not found in the trash,
// refused as restored meanwhile when it is back out of it.
func deletedDatabaseNotThereNow(app core.App, userID, workspaceID, id string, err error) error {
	if !errors.Is(err, sql.ErrNoRows) && !isPermissionDenied(err) && !errors.Is(err, errDatabaseRowPageNotFound) {
		return err
	}
	if _, back, readErr := deletedDatabaseBackSince(app, userID, workspaceID, id); readErr != nil {
		return readErr
	} else if back {
		return graphConflictError(errorCodeDatabaseDataSourceConflict,
			"This database was restored elsewhere in the meantime, so it wasn't deleted for good.")
	}
	return err
}
