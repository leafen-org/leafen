package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A batch asked to go into a database makes each top document's page at the
// importer's private top and turns it into the database's row before its
// text goes in (settleWorkspaceImportBatchPage). When the text is then
// refused or stopped, the row would stay behind empty in the database, where
// the same file brought in on its own leaves none (its page becomes the row
// only once it is in) and a refused document of any other batch leaves no
// page (takeBackWorkspaceImportBatchEmptyPage). So the row leaves its
// database again the way it came in, back into the page the batch made —
// but only while it holds nothing anyone put there: no value but its title,
// no sub-item, no dependency, and a page with no block, sub-page, database,
// comment or job — and that page then goes as any refused document's.

// workspaceImportBatchRowMutationID names the change that turns a batch's
// page into its database's row ("row") or back ("row-back"): by the page and
// when it was made, so a page made again under the same ID — the same file
// chosen again — is a change of its own, while a turn done again replays it.
func workspaceImportBatchRowMutationID(way, pageID, dataSourceID, made string) (string, string) {
	stamp := sha256.Sum256([]byte(made))
	digest := sha256.Sum256([]byte("workspace-import-" + way + "\x00" + pageID + "\x00" + dataSourceID + "\x00" + made))
	return "workspace-import-" + way + ":" + pageID + ":" + hex.EncodeToString(stamp[:6]), hex.EncodeToString(digest[:])
}

// takeWorkspaceImportBatchRowBack turns back into its page the row a
// refused top document of a batch asked to go into a database became, while
// the row is as the batch made it. It reports whether the document's page
// is a page the take-back may go on with: one that never became a row, or
// one turned back; a row someone put something in, or one its database
// keeps, stays the database's.
func (r *durableJobRunner) takeWorkspaceImportBatchRowBack(
	ctx context.Context, job storedJob, payload workspaceImportJobPayload, item storedWorkspaceImportBatchItem,
) (bool, error) {
	if payload.DataSourceID == "" || item.ParentPosition >= 0 {
		return true, nil
	}
	var row struct {
		ContainerPageID string `db:"container_page_id"`
		Made            string `db:"made"`
		Untouched       bool   `db:"untouched"`
	}
	err := r.app.DB().NewQuery(`
		SELECT [[row]].[[page_id]] AS [[container_page_id]], [[page]].[[created]] AS [[made]],
			[[row]].[[updated]] = [[row]].[[created]] AND [[row]].[[subitem_parent_id]] = '' AND [[row]].[[subitem_child_count]] = 0
			AND [[page]].[[workspace]] = {:workspaceId} AND NOT [[page]].[[in_trash]] AND NOT [[page]].[[notion_import_staging]]
			AND NOT [[page]].[[database_template]] AND [[page]].[[content]] = ''
			AND TRIM([[page]].[[title]]) = TRIM({:title}) AND [[page]].[[icon]] = '' AND [[page]].[[cover]] = ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_values}} AS [[value]]
				WHERE [[value]].[[row_id]] = [[row]].[[id]] AND [[value]].[[type]] <> 'title')
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_dependency_edges}} AS [[edge]]
				WHERE [[edge]].[[owner]] = [[row]].[[owner]] AND [[edge]].[[page_id]] = [[row]].[[page_id]]
					AND [[edge]].[[predecessor_row_id]] = [[row]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_dependency_edges}} AS [[edge]]
				WHERE [[edge]].[[owner]] = [[row]].[[owner]] AND [[edge]].[[page_id]] = [[row]].[[page_id]]
					AND [[edge]].[[successor_row_id]] = [[row]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[page_id]] = [[page]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[parent_id]] = [[page]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} WHERE [[page_id]] = [[page]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_comments}} WHERE [[page_id]] = [[page]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_jobs}} WHERE [[page_id]] = [[page]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_import_batch_items}}
				WHERE [[job_id]] = {:jobId} AND [[parent_position]] = {:position})
			AS [[untouched]]
		FROM {{leafen_database_rows}} AS [[row]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]] AND [[page]].[[data_source_id]] = [[row]].[[data_source_id]]
		WHERE [[row]].[[id]] = {:pageId} AND [[row]].[[data_source_id]] = {:sourceId}
	`).Bind(dbx.Params{
		"pageId": item.PageID, "sourceId": payload.DataSourceID, "workspaceId": job.WorkspaceID,
		"title": item.Title, "jobId": job.ID, "position": item.Position,
	}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		// Not its database's row: it never became one, or left it.
		return true, nil
	}
	if err != nil || !row.Untouched || r.ygo == nil {
		return false, err
	}
	mutationID, requestHash := workspaceImportBatchRowMutationID("row-back", item.PageID, payload.DataSourceID, row.Made)
	if _, err := r.ygo.convertDatabaseRowToPage(ctx, databaseRowToPageRequest{
		PrincipalID: job.Owner, RowID: item.PageID, ContainerPageID: row.ContainerPageID,
		MutationID: mutationID, RequestHash: requestHash, Lock: pageLockIgnored,
	}); err != nil {
		if ctx.Err() != nil {
			return false, err
		}
		// Its database or its place refused it (it changed meanwhile): the row stays.
		r.app.Logger().Warn("workspace import row kept in its database", "pageId", item.PageID, "dataSourceId", payload.DataSourceID, "error", err)
		return false, nil
	}
	return true, nil
}
