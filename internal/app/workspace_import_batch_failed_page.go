package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A batch makes a document's page right before its text goes in
// (makeWorkspaceImportBatchPageRows). When the text then doesn't go in —
// refused by the server, or stopped with the batch — the page would stay
// behind empty, where a file that couldn't be read gets none
// (loadWorkspaceImportBatchPagesLeft): the log's line already says it
// didn't come in. So the page goes again, but only while it holds nothing
// anyone put there and nothing else of the batch goes under it; its row then
// says its page isn't made, and the same file chosen again makes it anew
// under the same ID (reopenWorkspaceImportBatch).

// takeBackWorkspaceImportBatchEmptyPage takes out the page a batch made for
// a document that didn't come in, when it is still as the batch made it.
// A database's row page is its database's, and the empty page the batch was
// asked to fill is the person's: neither goes — but a top page the batch
// itself turned into the row of the database it was asked to go into turns
// back into its page first (takeWorkspaceImportBatchRowBack) and goes then.
func (r *durableJobRunner) takeBackWorkspaceImportBatchEmptyPage(
	ctx context.Context, job storedJob, payload workspaceImportJobPayload, item storedWorkspaceImportBatchItem,
) error {
	if item.Kind != workspaceImportBatchItemKindDocument || !item.PageReady || item.PageID == "" ||
		item.PageID == payload.ParentPageID {
		return nil
	}
	if page, err := r.takeWorkspaceImportBatchRowBack(ctx, job, payload, item); err != nil || !page {
		return err
	}
	err := r.app.RunInTransaction(func(txApp core.App) error {
		page, untouched, err := workspaceImportBatchPageUntouched(txApp, job, item)
		if err != nil || !untouched {
			return err
		}
		// One its person may no longer edit stays as it is.
		if _, err := authorizePage(txApp, job.Owner, item.PageID, permissionWorkspaceWrite); err != nil {
			if isPermissionDenied(err) {
				return nil
			}
			return err
		}
		// Its block leaves its parent's body with it, as Leafen's own
		// upkeep: no one removed a page. Where it stood is kept for the same
		// file chosen again (workspace_import_batch_subpage_place.go).
		if err := removeChildPageBlock(
			txApp, page.GetString("owner"), job.WorkspaceID, item.PageID, job.Owner, true,
			workspaceActivityGraphContext{Maintenance: true},
		); err != nil {
			return err
		}
		if err := keepWorkspaceImportBatchPagePlace(txApp, job.ID, item.PageID); err != nil {
			return err
		}
		if err := removeWorkspaceImportPageRecord(txApp, item.PageID); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			UPDATE {{leafen_workspace_import_batch_items}} SET [[page_ready]] = 0
			WHERE [[job_id]] = {:jobId} AND [[position]] = {:position}
		`).Bind(dbx.Params{"jobId": job.ID, "position": item.Position}).Execute()
		return err
	})
	// One a legal hold keeps, as those under a held page, stays as it is too:
	// the batch goes on, where the refusal had it ask again every turn.
	if errors.Is(err, errLegalHoldPreventsPermanentDelete) {
		return nil
	}
	return err
}

// workspaceImportBatchPageUntouched reports whether a document's page is
// still as its batch made it: in the batch's workspace and out of the trash,
// empty (workspaceImportPlaceIsEmpty) with no sub-page even in the trash and
// no comment, its name, icon and cover the batch's, no job naming it, and
// nothing of the batch going under it nor its parent a database.
func workspaceImportBatchPageUntouched(
	txApp core.App, job storedJob, item storedWorkspaceImportBatchItem,
) (*core.Record, bool, error) {
	page, err := txApp.FindRecordById(pagesCollection, item.PageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if page.GetString("workspace") != job.WorkspaceID || page.GetBool("in_trash") || page.GetBool("notion_import_staging") ||
		strings.TrimSpace(page.GetString("title")) != strings.TrimSpace(item.Title) ||
		page.GetString("icon") != "" || page.GetString("cover") != "" {
		return nil, false, nil
	}
	if empty, err := workspaceImportPlaceIsEmpty(txApp, item.PageID); err != nil || !empty {
		return nil, false, err
	}
	var held int
	err = txApp.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[parent_id]] = {:pageId})
			OR EXISTS (SELECT 1 FROM {{leafen_comments}} WHERE [[page_id]] = {:pageId})
			OR EXISTS (SELECT 1 FROM {{leafen_jobs}} WHERE [[page_id]] = {:pageId})
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}}
				WHERE [[job_id]] = {:jobId} AND [[parent_position]] = {:position})
			OR EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}}
				WHERE [[job_id]] = {:jobId} AND [[position]] = {:parent} AND [[kind]] = {:database})
	`).Bind(dbx.Params{
		"pageId": item.PageID, "jobId": job.ID, "position": item.Position, "parent": item.ParentPosition,
		"database": workspaceImportBatchItemKindDatabase,
	}).Row(&held)
	return page, held == 0 && err == nil, err
}

// dropWorkspaceImportBatchFailedSubPageBlocks takes out of their parents'
// bodies, as the batch ends — done or cancelled —, the sub-page blocks naming
// files of the batch that didn't come in and have no page: an exported page
// names its sub-pages
// in its text (leafen-subpage), and the block it puts there stands for a
// page made only when that file goes in. With no page, the block would stay
// unseen in the body, a sub-page that isn't there. Where each stood is kept,
// for the same file chosen again (workspace_import_batch_subpage_place.go).
// One pass, each block on its own so a person's edits go between them, the
// last in a body first: a block's place names the block before it, which
// may be another of them taken out after it and put back before it.
func (r *durableJobRunner) dropWorkspaceImportBatchFailedSubPageBlocks(job storedJob) error {
	type failedSubPageBlock struct {
		PageID   string `db:"page_id"`
		Owner    string `db:"owner"`
		Position string `db:"position"`
	}
	for after := (failedSubPageBlock{}); ; {
		rows := []failedSubPageBlock{}
		if err := r.app.DB().NewQuery(`
			SELECT [[item]].[[page_id]], [[block]].[[owner]], [[block]].[[position]]
			FROM {{leafen_workspace_import_batch_items}} AS [[item]]
			JOIN {{leafen_blocks}} AS [[block]]
				ON [[block]].[[id]] = [[item]].[[page_id]] AND [[block]].[[type]] = 'child_page'
				AND [[block]].[[workspace_id]] = {:workspaceId}
			WHERE [[item]].[[job_id]] = {:jobId}
				AND [[item]].[[state]] IN ('failed', 'cancelled') AND [[item]].[[page_id]] <> ''
				AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = [[item]].[[page_id]])
				AND ({:first} OR [[block]].[[position]] < {:position}
					OR [[block]].[[position]] = {:position} AND [[block]].[[id]] < {:pageId})
			ORDER BY [[block]].[[position]] DESC, [[block]].[[id]] DESC LIMIT {:limit}
		`).Bind(dbx.Params{
			"jobId": job.ID, "workspaceId": job.WorkspaceID, "first": after.PageID == "",
			"position": after.Position, "pageId": after.PageID, "limit": workspaceImportBatchPagesPerTurn,
		}).All(&rows); err != nil || len(rows) == 0 {
			return err
		}
		for _, row := range rows {
			if err := r.app.RunInTransaction(func(txApp core.App) error {
				if err := removeChildPageBlock(
					txApp, row.Owner, job.WorkspaceID, row.PageID, job.Owner, true,
					workspaceActivityGraphContext{Maintenance: true},
				); err != nil {
					return err
				}
				return keepWorkspaceImportBatchPagePlace(txApp, job.ID, row.PageID)
			}); err != nil {
				return err
			}
			after = row
		}
	}
}

// removeWorkspaceImportPageRecord takes out a page an import made, with
// what Leafen keeps beside a page (its search rows, history, collaboration
// state), as a page deleted for good goes. The lanes before 4 are jobs
// naming the page: an import's own, which go as it ends.
func removeWorkspaceImportPageRecord(txApp core.App, pageID string) error {
	for lane := 4; lane < pagePermanentDeleteCleanupLaneCount; {
		more, err := cleanPagePermanentDeleteResidueLane(txApp, pageID, lane)
		if err != nil {
			return err
		}
		if !more {
			lane++
		}
	}
	page, err := txApp.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return err
	}
	return txApp.Delete(page)
}
