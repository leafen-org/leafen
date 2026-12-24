package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block moved out of a database page once left its discussion behind there
// (comment_places.go), so a file, or a workspace moving to another server,
// may hold a comment kept on one page while its block is on another. The
// import refused the whole for one. Such a comment comes in on the page it was
// kept on and waits there for its block, and once the pages are in, and who
// could open them, it goes where its block is unless that opens to someone new
// (settleWaitingComments); where the file has no line of the block it stays, as
// one whose block is deleted does (workspaceImportArchiveCommentPlace).

// workspaceImportArchiveCommentWaits is the block, by its ID here, that a
// comment kept away from it waits for, a reply the block its discussion is
// on; "" for a comment kept where its block is.
func workspaceImportArchiveCommentWaits(db *sql.DB, value archiveCommentValue) (string, error) {
	blockID := value.BlockID
	if value.ParentID != "" {
		var first sql.NullString
		err := db.QueryRow(`SELECT json_extract(value_json, '$.blockId') FROM entities WHERE kind = ? AND source_id = ?`,
			workspaceExportItemComment, value.ParentID).Scan(&first)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", workspaceImportStorageError(err)
		}
		if err == nil {
			blockID = first.String
		}
	}
	if blockID == "" {
		return "", nil
	}
	kept := firstNonempty(value.TargetID, value.PageID)
	for _, kind := range []string{workspaceExportItemBlock, workspaceExportItemRowPageBlock} {
		var pageID, rowID string
		err := db.QueryRow(`SELECT page_id, COALESCE(json_extract(value_json, '$.rowId'), '') FROM entities WHERE kind = ? AND source_id = ?`,
			kind, blockID).Scan(&pageID, &rowID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", workspaceImportStorageError(err)
		}
		if firstNonempty(rowID, pageID) == kept {
			return "", nil
		}
		return workspaceImportArchiveHeldReference(db, []string{kind}, blockID)
	}
	return "", nil
}

// loadWorkspaceImportCommentParents reads the discussions' first comments
// already brought in, which their replies stand with.
func loadWorkspaceImportCommentParents(
	app core.App, jobID string, ids []string,
) (map[string]workspaceImportCommentParentOwner, error) {
	result := map[string]workspaceImportCommentParentOwner{}
	if len(ids) == 0 {
		return result, nil
	}
	params := dbx.Params{"jobId": jobID}
	list := workspaceImportCommentQueryList(params, "parent", ids)
	rows := []workspaceImportCommentParentOwner{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[target_kind]],[[target_id]],[[block_id]] FROM {{leafen_comments}}
		WHERE [[workspace_import_job_id]]={:jobId} AND [[id]] IN (` + list + `)
	`).Bind(params).All(&rows)
	for _, row := range rows {
		result[row.ID] = row
	}
	return result, err
}
