package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export of a page with its sub-pages, or of a block with what is under
// it, first walks down from it and records what it takes, one depth after
// another. A step of the walk reads what is under as many pages (or blocks)
// of a depth as it has room for, in one read, and records what it found in
// one write. One page a step cost a table of 10,000 rows, each a page of its
// own to look under, 10,000 steps and most of the export's time.
//
// A step is a transaction, and people's writes go between two; its size
// follows how long the ones before it held the write connection
// (write_steps.go).
var workspaceExportScopeSteps = writeSteps{first: 8 * workspaceExportScopeTurnItems, least: workspaceExportScopeTurnItems}

// workspaceExportScopeStepMost is the most pages, or blocks, a step looks
// under and the most it finds: a step stays a short write on a quick server.
const workspaceExportScopeStepMost = 1024

// workspaceExportScopeAbove is a page or a block a step looks under, and the
// last of what is under it that an earlier step found.
type workspaceExportScopeAbove [3]string

// workspaceExportScopeAboveJSON is a step's pages or blocks as its read
// takes them: json_each's key is the place each has among them.
func workspaceExportScopeAboveJSON[T any](items []T, above func(T) workspaceExportScopeAbove) (string, error) {
	listed := make([]workspaceExportScopeAbove, len(items))
	for index, item := range items {
		listed[index] = above(item)
	}
	encoded, err := json.Marshal(listed)
	return string(encoded), err
}

// workspaceExportScopeWindow is how many of the found a step takes, most at
// most, and how many of the looked under it is done with. found has one more
// than the step takes when more are left: the one that stands above it is
// looked under again, from where this step stops.
func workspaceExportScopeWindow[T any](found []T, above func(T) int, lookedUnder, most int) (taken, done int) {
	if len(found) <= most {
		return len(found), lookedUnder
	}
	return most, above(found[most])
}

// alikeWorkspaceExportScope is how many of the first items stand as deep as
// the first of them, a page export's root always alone: what a database's
// archive takes of it is its own (expandWorkspaceExportPageScope).
func alikeWorkspaceExportScope[T any](items []T, depth func(T) (discovered int, root bool)) int {
	first, root := depth(items[0])
	if root {
		return 1
	}
	for index, item := range items {
		if discovered, root := depth(item); root || discovered != first {
			return index
		}
	}
	return len(items)
}

// expandWorkspaceExportPageScope takes a page export's next step down, of
// most pages at most, and says how many it dealt with.
func expandWorkspaceExportPageScope(
	app core.App, job storedJob, payload workspaceExportJobPayload, authorization workspaceExportScopeAuthorization, most int,
) (int, error) {
	parents := []storedWorkspaceExportScopePage{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]], [[child_created_cursor]], [[child_id_cursor]], [[discovered]], [[is_root]]
		FROM {{leafen_workspace_export_scope_pages}}
		WHERE [[job_id]] = {:jobId} AND [[expanded]] = FALSE
		ORDER BY [[discovered]], [[page_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": job.ID, "limit": most}).All(&parents); err != nil || len(parents) == 0 {
		return 0, err
	}
	parents = parents[:alikeWorkspaceExportScope(parents, func(page storedWorkspaceExportScopePage) (int, bool) { return page.Discovered, page.Root })]
	// A page's children are its sub-pages and the pages of its databases,
	// whose own sub-pages and databases are the page's too. A database's
	// archive takes of the page holding it only the database's pages. A child
	// behind a deletion's fence stays out with everything under it.
	subPages, rows := "TRUE", "TRUE"
	if parents[0].Root && workspaceExportDatabaseArchive(payload) {
		subPages, rows = "FALSE", workspaceExportDatabaseArchiveSourceSQL("[[row]].[[data_source_id]]")
	}
	wikiPages := workspaceExportRendersDocuments(payload.Format) && subPages == "TRUE"
	above, err := workspaceExportScopeAboveJSON(parents, func(page storedWorkspaceExportScopePage) workspaceExportScopeAbove {
		return workspaceExportScopeAbove{page.PageID, page.ChildCreatedCursor, page.ChildIDCursor}
	})
	if err != nil {
		return 0, err
	}
	children := []discoveredWorkspaceExportPage{}
	if err := app.DB().NewQuery(`
		SELECT [[above]], [[id]], [[created]], [[row_page]] FROM (
			SELECT [[above]].[[key]] AS [[above]], [[page]].[[id]], [[page]].[[created]], FALSE AS [[row_page]]
			FROM json_each({:above}) AS [[above]]
			CROSS JOIN {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[owner]] = {:ownerId}
				AND [[page]].[[parent_id]] = json_extract([[above]].[[value]], '$[0]')
				AND ` + workspaceExportScopeAfterSQL + `
				AND [[page]].[[notion_import_staging]] = FALSE AND [[page]].[[in_trash]] = FALSE AND ` + subPages + `
				AND ` + pageWithoutOwnDeletionFenceSQL("[[page]].[[id]]") + `
			UNION ALL
			SELECT [[above]].[[key]] AS [[above]], [[page]].[[id]], [[page]].[[created]], TRUE AS [[row_page]]
			FROM json_each({:above}) AS [[above]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]]
			CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[row]].[[id]]
			WHERE [[row]].[[workspace_id]] = {:workspaceId} AND [[row]].[[owner]] = {:ownerId}
				AND [[row]].[[page_id]] = json_extract([[above]].[[value]], '$[0]') AND ` + rows + `
				AND ` + workspaceExportScopeAfterSQL + `
				AND ` + pageWithoutOwnDeletionFenceSQL("[[page]].[[id]]") + workspaceExportWikiSubPagesSQL(wikiPages) + `
		)
		ORDER BY [[above]], [[created]], [[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": authorization.Workspace.WorkspaceID, "ownerId": authorization.Workspace.OwnerID,
		"above": above, "limit": most + 1, "targetId": payload.Scope.TargetID,
	}).All(&children); err != nil {
		return 0, err
	}
	taken, done := workspaceExportScopeWindow(children, func(page discoveredWorkspaceExportPage) int { return page.Above }, len(parents), most)
	// Those the exporter opens (workspace_export_private_opens.go).
	if err := recordWorkspaceExportChildren(app, job, authorization.Workspace.PrincipalID, parents, children[:taken]); err != nil {
		return 0, err
	}
	ids := make([]string, done)
	for index := range ids {
		ids[index] = parents[index].PageID
	}
	if err := markWorkspaceExportScopeExpanded(app, workspaceExportScopePagesTable, "page_id", job.ID, ids); err != nil {
		return 0, err
	}
	if done < len(parents) && taken > 0 && children[taken-1].Above == done {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_workspace_export_scope_pages}}
			SET [[child_created_cursor]] = {:afterCreated}, [[child_id_cursor]] = {:afterId}
			WHERE [[job_id]] = {:jobId} AND [[page_id]] = {:pageId} AND [[expanded]] = FALSE
		`).Bind(dbx.Params{
			"afterCreated": children[taken-1].Created, "afterId": children[taken-1].ID,
			"jobId": job.ID, "pageId": parents[done].PageID,
		}).Execute(); err != nil {
			return 0, err
		}
	}
	return done + taken, nil
}

// workspaceExportScopeAfterSQL holds for a page after the last found under
// the one above it.
const workspaceExportScopeAfterSQL = `([[page]].[[created]], [[page]].[[id]]) >
	(json_extract([[above]].[[value]], '$[1]'), json_extract([[above]].[[value]], '$[2]'))`

// markWorkspaceExportScopeExpanded says all that is under these is recorded.
func markWorkspaceExportScopeExpanded(app core.App, table, column, jobID string, ids []string) error {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{` + table + `}} SET [[expanded]] = TRUE
		WHERE [[job_id]] = {:jobId} AND [[` + column + `]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"jobId": jobID, "ids": string(encoded)}).Execute()
	return err
}

// expandWorkspaceExportBlockScope takes a block export's next step down, of
// most blocks at most, and says how many it dealt with.
func expandWorkspaceExportBlockScope(
	app core.App, job storedJob, authorization workspaceExportScopeAuthorization, most int,
) (int, error) {
	parents := []storedWorkspaceExportScopeBlock{}
	if err := app.DB().NewQuery(`
		SELECT [[block_id]], [[page_id]], [[child_position_cursor]], [[child_id_cursor]], [[discovered]]
		FROM {{leafen_workspace_export_scope_blocks}}
		WHERE [[job_id]] = {:jobId} AND [[expanded]] = FALSE
		ORDER BY [[discovered]], [[block_id]] LIMIT {:limit}
	`).Bind(dbx.Params{"jobId": job.ID, "limit": most}).All(&parents); err != nil || len(parents) == 0 {
		return 0, err
	}
	parents = parents[:alikeWorkspaceExportScope(parents, func(block storedWorkspaceExportScopeBlock) (int, bool) { return block.Discovered, false })]
	above, err := workspaceExportScopeAboveJSON(parents, func(block storedWorkspaceExportScopeBlock) workspaceExportScopeAbove {
		return workspaceExportScopeAbove{block.BlockID, block.ChildPositionCursor, block.ChildIDCursor}
	})
	if err != nil {
		return 0, err
	}
	// Every block under a block stands on its page.
	children := []discoveredWorkspaceExportBlock{}
	if err := app.DB().NewQuery(`
		SELECT [[above]].[[key]] AS [[above]], [[block]].[[id]], [[block]].[[position]]
		FROM json_each({:above}) AS [[above]]
		CROSS JOIN {{leafen_blocks}} AS [[block]]
		WHERE [[block]].[[workspace_id]] = {:workspaceId} AND [[block]].[[owner]] = {:ownerId}
			AND [[block]].[[page_id]] = {:pageId} AND [[block]].[[parent_id]] = json_extract([[above]].[[value]], '$[0]')
			AND ([[block]].[[position]], [[block]].[[id]]) >
				(json_extract([[above]].[[value]], '$[1]'), json_extract([[above]].[[value]], '$[2]'))
		ORDER BY [[above]].[[key]], [[block]].[[position]], [[block]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": authorization.Workspace.WorkspaceID, "ownerId": authorization.Workspace.OwnerID,
		"pageId": parents[0].PageID, "above": above, "limit": most + 1,
	}).All(&children); err != nil {
		return 0, err
	}
	taken, done := workspaceExportScopeWindow(children, func(block discoveredWorkspaceExportBlock) int { return block.Above }, len(parents), most)
	found := make([][2]string, taken)
	for index, child := range children[:taken] {
		found[index] = [2]string{child.ID, parents[child.Above].BlockID}
	}
	encoded, err := json.Marshal(found)
	if err != nil {
		return 0, err
	}
	if _, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_export_scope_blocks}}
			([[job_id]], [[block_id]], [[page_id]], [[parent_id]], [[is_root]], [[expanded]], [[discovered]])
		SELECT {:jobId}, json_extract([[found]].[[value]], '$[0]'), {:pageId}, json_extract([[found]].[[value]], '$[1]'), FALSE, FALSE, {:discovered}
		FROM json_each({:found}) AS [[found]] WHERE TRUE ORDER BY [[found]].[[key]]
		ON CONFLICT ([[job_id]], [[block_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"jobId": job.ID, "pageId": parents[0].PageID, "found": string(encoded), "discovered": parents[0].Discovered + 1,
	}).Execute(); err != nil {
		return 0, err
	}
	ids := make([]string, done)
	for index := range ids {
		ids[index] = parents[index].BlockID
	}
	if err := markWorkspaceExportScopeExpanded(app, workspaceExportScopeBlocksTable, "block_id", job.ID, ids); err != nil {
		return 0, err
	}
	if done < len(parents) && taken > 0 && children[taken-1].Above == done {
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_workspace_export_scope_blocks}}
			SET [[child_position_cursor]] = {:afterPosition}, [[child_id_cursor]] = {:afterId}
			WHERE [[job_id]] = {:jobId} AND [[block_id]] = {:blockId} AND [[expanded]] = FALSE
		`).Bind(dbx.Params{
			"afterPosition": children[taken-1].Position, "afterId": children[taken-1].ID,
			"jobId": job.ID, "blockId": parents[done].BlockID,
		}).Execute(); err != nil {
			return 0, err
		}
	}
	return done + taken, nil
}
