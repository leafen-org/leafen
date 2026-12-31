package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page a legal hold keeps goes on being kept wherever it is taken while the
// hold is in force, with everything under it. It was kept where it stood
// alone: put under another page, or moved to another workspace than the held
// one, by anyone who may move it, it was deleted for good while the hold said
// it kept it (2026-12-31). Nobody is refused the move, or told by it that
// there is a hold.
//
// The data file notes each such page as it leaves (legal_hold_moved_pages_schema.go),
// by the hold and which of its scopes kept it: a hold released, or a page or
// workspace taken out of one, lets go of what left it too. The page is asked
// about as one a hold is set on, itself and every page above it
// (legal_hold_page_path.go) — in whichever organization's workspace it is by
// now, whose administrators can't release the hold and are told only that one
// keeps it.

// legalHoldMovedPagesSQL is what follows FROM and joins to read which active
// holds keep a page they kept where it was: [[moved_page]] the line and
// [[moved_hold]] the hold.
func legalHoldMovedPagesSQL() string {
	return `{{` + legalHoldMovedPagesTable + `}} AS [[moved_page]]
			CROSS JOIN {{leafen_organization_legal_holds}} AS [[moved_hold]] ON [[moved_hold]].[[id]] = [[moved_page]].[[hold_id]]
				AND [[moved_hold]].[[status]] = 'active'`
}

// legalHoldMovedPageItselfSQL is true, in SQL, while such a hold keeps the
// page (pageID, an SQL value) itself, asked of a page met on a walk down.
func legalHoldMovedPageItselfSQL(pageID string) string {
	return `EXISTS (SELECT 1 FROM ` + legalHoldMovedPagesSQL() + ` WHERE [[moved_page]].[[page_id]] = ` + pageID + `)`
}

// anyLegalHoldMovedPageSQL is true while there is any such page: on nearly
// every server there is none, and nothing more is asked. A hold released
// keeps its lines, which its own list still has.
const anyLegalHoldMovedPageSQL = `EXISTS (SELECT 1 FROM {{leafen_organization_legal_holds}} AS [[any_hold]]
			WHERE [[any_hold]].[[status]] = 'active' AND EXISTS (SELECT 1 FROM {{` + legalHoldMovedPagesTable + `}} AS [[any_moved]]
				WHERE [[any_moved]].[[hold_id]] = [[any_hold]].[[id]]))`

// legalHoldMovedPageInWorkspaceSQL is true, in SQL, while the workspace
// (workspaceID, an SQL value) has one.
func legalHoldMovedPageInWorkspaceSQL(workspaceID string) string {
	return `EXISTS (SELECT 1 FROM ` + legalHoldMovedPagesSQL() + `
			CROSS JOIN {{leafen_pages}} AS [[moved_here]] ON [[moved_here]].[[id]] = [[moved_page]].[[page_id]]
				AND [[moved_here]].[[workspace]] = ` + workspaceID + `)`
}

// legalHoldMovedPagesInSQL is, as a SELECT of page IDs (their column id), the
// pages in the workspace (workspaceID, an SQL value) the hold (holdID, an SQL
// value) keeps for having kept them where they were, each with what is under
// it: what the hold's lists and its evidence have beside what it is set on.
func legalHoldMovedPagesInSQL(holdID, workspaceID string) string {
	return `SELECT [[moved_here]].[[id]] FROM {{` + legalHoldMovedPagesTable + `}} AS [[moved_page]]
			CROSS JOIN {{leafen_pages}} AS [[moved_here]] ON [[moved_here]].[[id]] = [[moved_page]].[[page_id]] AND [[moved_here]].[[workspace]] = ` + workspaceID + `
			WHERE [[moved_page]].[[hold_id]] = ` + holdID
}

// legalHoldMovedPagesWorkspacesSQL is, as a SELECT of workspace IDs, those
// the hold (holdID, an SQL value) has such a page in.
func legalHoldMovedPagesWorkspacesSQL(holdID string) string {
	return `SELECT [[moved_here]].[[workspace]] FROM {{` + legalHoldMovedPagesTable + `}} AS [[moved_page]]
			CROSS JOIN {{leafen_pages}} AS [[moved_here]] ON [[moved_here]].[[id]] = [[moved_page]].[[page_id]]
			WHERE [[moved_page]].[[hold_id]] = ` + holdID
}

// legalHoldKeepsMovedPages reports whether an active hold keeps one of the
// pages, or in all of the workspace one, for having kept it, or a page it is
// under, where that was.
func legalHoldKeepsMovedPages(app core.App, target legalHoldDeletionTarget) (bool, error) {
	if !tableKnown(app, legalHoldMovedPagesTable) {
		return false, nil
	}
	encoded, err := json.Marshal(target.PageIDs)
	if err != nil {
		return false, err
	}
	condition := `EXISTS (` + legalHoldPagePathSQL("SELECT [[value]] FROM json_each({:pages})") + `SELECT 1 FROM [[held_path]]
		WHERE ` + legalHoldMovedPageItselfSQL("[[held_path]].[[id]]") + `)`
	if target.EntireWorkspace {
		condition = `(` + condition + ` OR ` + legalHoldMovedPageInWorkspaceSQL("{:workspaceId}") + `)`
	}
	var kept bool
	err = app.DB().NewQuery(`SELECT ` + anyLegalHoldMovedPageSQL + ` AND ` + condition).
		Bind(dbx.Params{"pages": string(encoded), "workspaceId": target.WorkspaceID}).Row(&kept)
	return kept, err
}

// legalHoldCustodianKeepsMovingPageSQL is legalHoldCustodianKeepsPageSQL for a
// page on its way to another workspace, whose blocks and kept edits go a step
// before it or after: they are asked for by the page alone.
func legalHoldCustodianKeepsMovingPageSQL(hold, custodian, page string) string {
	interactions := `SELECT 1 FROM {{leafen_page_interactions}} AS [[moving_interaction]]
				WHERE [[moving_interaction]].[[page_id]] = ` + page + `.[[id]] AND [[moving_interaction]].[[user_id]] = ` + custodian
	return `((` + hold + `.[[notion_admin_version]] = 0 AND (
				` + page + `.[[created_by]] = ` + custodian + ` OR ` + page + `.[[last_edited_by]] = ` + custodian + `
				OR EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[moving_block]] WHERE [[moving_block]].[[page_id]] = ` + page + `.[[id]]
					AND (` + custodian + ` IN ([[moving_block]].[[created_by]], [[moving_block]].[[last_edited_by]])))
				OR EXISTS (` + interactions + ` AND ` + legalHoldMadeOrEditedSQL("[[moving_interaction]]") + `)))
			OR (` + hold + `.[[notion_admin_version]] != 0 AND EXISTS (` + interactions + ` AND ` + legalHoldInteractionChosenSQL(hold, "[[moving_interaction]]") + `)))`
}

// keepLegalHoldPagesMovedBefore keeps, as an update brings this, the pages
// that left what a hold in force kept them by for another workspace since the
// hold was made: such a move keeps where the page was (leafen_page_workspace_moves).
// One put elsewhere in its workspace left no such line and can't be told.
func keepLegalHoldPagesMovedBefore(app core.App) error {
	_, err := app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{` + legalHoldMovedPagesTable + `}} ([[page_id]], [[hold_id]], [[kind]], [[target_id]], [[moved_at]])
		SELECT [[left]].[[root_page_id]], [[scope]].[[hold_id]], [[scope]].[[kind]], [[scope]].[[target_id]], [[left]].[[updated_at]]
		FROM {{leafen_page_workspace_moves}} AS [[left]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[left]].[[root_page_id]] AND [[page]].[[workspace]] != [[left]].[[source_workspace_id]]
		JOIN {{leafen_workspaces}} AS [[source]] ON [[source]].[[id]] = [[left]].[[source_workspace_id]]
		JOIN {{leafen_workspaces}} AS [[now]] ON [[now]].[[id]] = [[page]].[[workspace]]
		JOIN {{leafen_organization_legal_hold_scopes}} AS [[scope]] ON [[scope]].[[organization_id]] = [[source]].[[organization]]
		JOIN {{leafen_organization_legal_holds}} AS [[hold]] ON [[hold]].[[id]] = [[scope]].[[hold_id]]
			AND [[hold]].[[status]] = 'active' AND [[hold]].[[created_at]] <= [[left]].[[updated_at]]
		WHERE [[left]].[[phase]] = 'completed' AND [[left]].[[updated_at]] > 0 AND (
			([[scope]].[[kind]] = 'workspace' AND [[scope]].[[target_id]] = [[left]].[[source_workspace_id]])
			OR ([[scope]].[[kind]] = 'page' AND [[scope]].[[target_id]] IN (` + legalHoldPagePathSQL("SELECT [[left]].[[root_parent_id]]") + `SELECT [[id]] FROM [[held_path]]))
			OR ([[now]].[[organization]] != [[source]].[[organization]] AND ([[scope]].[[kind]] = 'all'
				OR ([[scope]].[[kind]] = 'page' AND [[scope]].[[target_id]] = [[left]].[[root_page_id]]))))
	`).Execute()
	return err
}
