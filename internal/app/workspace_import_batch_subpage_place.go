package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch page's block leaves its parent's body when the page's file
// doesn't come in: the block an exported page's text stood for a sub-page
// that has no page (dropWorkspaceImportBatchFailedSubPageBlocks), and the
// block of an empty page a refused document had
// (takeBackWorkspaceImportBatchEmptyPage). Where it stood — its container
// and the block before it, as a trashed sub-page's place is kept — waits
// beside the batch's job with the words of its mentions
// (workspace_import_batch_unlinked.go, Place "subpage"), and goes with the
// job. The same file chosen again, its page made anew under the same ID,
// puts its block back on that line (restoreChildPageBlock) — after the block
// that was before it, or where that one goes while it is another such block
// still away, at its container's start when it was first — rather than at
// the body's end; a place someone changed meanwhile (the block before it
// gone) leaves it at the end. A place is found by the page it was of
// (migration 969's index), so a page made again reads its own and those of
// the blocks before it, however many the batch kept.

// workspaceImportUnlinkedSubPage is the Place of a sub-page block's spot.
const workspaceImportUnlinkedSubPage = "subpage"

// keepWorkspaceImportBatchPagePlace moves beside the batch's job the place
// removeChildPageBlock kept for a batch page's block, which the page's going
// for good would forget and which no page of it holds otherwise.
func keepWorkspaceImportBatchPagePlace(txApp core.App, jobID, pageID string) error {
	place := struct {
		ParentPageID string `db:"parent_page_id"`
		ContainerID  string `db:"parent_block_id"`
		AfterID      string `db:"after_id"`
	}{}
	err := txApp.DB().NewQuery(`
		SELECT [[parent_page_id]], [[parent_block_id]], [[after_id]] FROM {{leafen_child_page_block_places}}
		WHERE [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"pageId": pageID}).One(&place)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := txApp.DB().NewQuery(`DELETE FROM {{leafen_child_page_block_places}} WHERE [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"pageId": pageID}).Execute(); err != nil {
		return err
	}
	return keepWorkspaceImportUnlinked(txApp, jobID, []workspaceImportUnlinkedMention{{
		PageID: place.ParentPageID, Target: pageID, Place: workspaceImportUnlinkedSubPage,
		Container: place.ContainerID, After: place.AfterID,
	}})
}

// workspaceImportBatchKeptPlace is where the block of a batch's page stood
// in parentID's body, the last kept of it, and whether one waits. Its rows
// are read by the page's ID alone and the last picked here: put in order by
// the job's, the read walked the job's places back from its last.
func workspaceImportBatchKeptPlace(app core.App, jobID, parentID, pageID string) (workspaceImportUnlinkedMention, bool, error) {
	rows := []struct {
		Seq    int    `db:"seq"`
		Record string `db:"record_json"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[seq]], [[record_json]] FROM {{leafen_workspace_import_batch_unlinked}}
		WHERE [[job_id]] = {:jobId} AND json_extract([[record_json]], '$.place') = {:place}
			AND json_extract([[record_json]], '$.target') = {:pageId}
			AND json_extract([[record_json]], '$.pageId') = {:parentId}
	`).Bind(dbx.Params{"jobId": jobID, "place": workspaceImportUnlinkedSubPage, "pageId": pageID, "parentId": parentID}).All(&rows); err != nil {
		return workspaceImportUnlinkedMention{}, false, err
	}
	place, found, last := workspaceImportUnlinkedMention{}, false, 0
	for _, row := range rows {
		read := workspaceImportUnlinkedMention{}
		if row.Seq > last && json.Unmarshal([]byte(row.Record), &read) == nil {
			place, found, last = read, true, row.Seq
		}
	}
	return place, found, nil
}

// workspaceImportBatchPlaceKept says whether a page about to be made under
// parentID had its block in that parent's body before, its place waiting
// beside the batch's job (keepWorkspaceImportBatchPagePlace).
func workspaceImportBatchPlaceKept(app core.App, jobID, pageID, parentID string) (bool, error) {
	if parentID == "" {
		return false, nil
	}
	var kept bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_unlinked}}
			WHERE [[job_id]] = {:jobId} AND json_extract([[record_json]], '$.place') = {:place}
				AND json_extract([[record_json]], '$.target') = {:pageId}
				AND json_extract([[record_json]], '$.pageId') = {:parentId})
	`).Bind(dbx.Params{"jobId": jobID, "place": workspaceImportUnlinkedSubPage, "pageId": pageID, "parentId": parentID}).Row(&kept)
	return kept, err
}

// putWorkspaceImportBatchPageBack puts the block of a batch's page made again
// where it stood (keepWorkspaceImportBatchPagePlace), as the batch's person, and
// lets its kept place go.
func putWorkspaceImportBatchPageBack(txApp core.App, jobID, workspaceID, parentID, pageID, actorID string) error {
	place, _, err := workspaceImportBatchKeptPlace(txApp, jobID, parentID, pageID)
	if err != nil {
		return err
	}
	// The block before it away as well, it goes where that one goes.
	after := place.After
	for seen := map[string]bool{}; after != "" && !seen[after]; {
		var there bool
		if err := txApp.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[page_id]] = {:parentId})
		`).Bind(dbx.Params{"id": after, "parentId": parentID}).Row(&there); err != nil {
			return err
		}
		before, away, err := workspaceImportBatchKeptPlace(txApp, jobID, parentID, after)
		if err != nil {
			return err
		}
		if there || !away || before.Container != place.Container {
			break
		}
		seen[after] = true
		after = before.After
	}
	parent, err := txApp.FindRecordById(pagesCollection, parentID)
	if err != nil {
		return err
	}
	if err := rememberChildPageBlockPlace(txApp, pageID, workspaceID, parentID, place.Container, after); err != nil {
		return err
	}
	if err := restoreChildPageBlock(txApp, parent.GetString("owner"), workspaceID, parentID, pageID, actorID, true); err != nil {
		return err
	}
	_, err = txApp.DB().NewQuery(`
		DELETE FROM {{leafen_workspace_import_batch_unlinked}}
		WHERE [[job_id]] = {:jobId} AND json_extract([[record_json]], '$.place') = {:place}
			AND json_extract([[record_json]], '$.target') = {:pageId}
	`).Bind(dbx.Params{"jobId": jobID, "place": workspaceImportUnlinkedSubPage, "pageId": pageID}).Execute()
	return err
}
