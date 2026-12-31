package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// askedTrashedPagesKeptByLegalHold is, of the asked pages, in their order,
// those in the trash a hold keeps by the whole walk's rule: in the trash, by
// itself or under a page there (a database page or a template under the page
// holding its database, one trashed with the database page it went with), or a
// page of a data source there, and held itself, by a page above it or with a
// held page under it there. It walks up from each asked page to find it in the
// trash and down from it alone, so it reads what is above and under the asked
// pages, not the whole trash. whole is whether a hold keeps every page (no organization module
// and a hold active).
//
// The holds are those legalHoldRetainsPageSQL reads — the whole
// organization, the workspace, a page, a custodian whose page it is — read
// once for the request rather than for each page under an asked one: a hold
// on the organization or the workspace keeps every asked page in the trash
// with no walk down; a page's own hold, or one that kept it before it was
// moved, is one of the pages held, and a
// custodian's judgement reads the custodians' holds already read; and an
// asked page stops at the first held page under it. Each page of a trashed
// page's database of 10,000 rows looked up the workspace, the
// organization's scopes and their holds again (1.3–2.5 s on a NAS-class
// server, 2026-12-12). A trashed row the walk finds under a page is read by
// the page it went with (idx_leafen_database_row_trash_root): read by the
// workspace's trashed rows, each page of the walk read all of them.
func askedTrashedPagesKeptByLegalHold(app core.App, workspaceID string, asked []string, whole bool) ([]string, error) {
	encoded, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	wholeValue := 0
	if whole {
		wholeValue = 1
	}
	holds := func(kind, columns string) string {
		return `SELECT ` + columns + ` FROM {{leafen_workspaces}} AS [[hold_workspace]]
			JOIN {{leafen_organization_legal_hold_scopes}} AS [[hold_scope]]
				ON [[hold_scope]].[[organization_id]] = [[hold_workspace]].[[organization]] AND ` + kind + `
			JOIN {{leafen_organization_legal_holds}} AS [[hold]]
				ON [[hold]].[[id]] = [[hold_scope]].[[hold_id]] AND [[hold]].[[organization_id]] = [[hold_scope]].[[organization_id]]
			WHERE [[hold_workspace]].[[id]] = {:workspaceId} AND [[hold]].[[status]] = 'active'`
	}
	kept := []string{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[up]] ([[asked]], [[id]]) AS (
			SELECT DISTINCT trim([[value]]), trim([[value]]) FROM json_each({:asked})
			UNION
			SELECT [[up]].[[asked]], [[page]].[[parent_id]] FROM [[up]]
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[up]].[[id]]
			WHERE [[page]].[[parent_id]] != ''
			UNION
			SELECT [[up]].[[asked]], [[row]].[[page_id]] FROM [[up]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[up]].[[id]]
			UNION
			SELECT [[up]].[[asked]], [[template]].[[page_id]] FROM [[up]]
			JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[id]] = [[up]].[[id]]
			UNION
			SELECT [[up]].[[asked]], [[row_trash]].[[root_row_id]] FROM [[up]]
			JOIN {{leafen_database_row_trash}} AS [[row_trash]] ON [[row_trash]].[[row_id]] = [[up]].[[id]]
				AND [[row_trash]].[[workspace_id]] = {:workspaceId} AND [[row_trash]].[[deleting]] = 0
		),
		[[trashed]] ([[id]]) AS (
			SELECT DISTINCT [[up]].[[asked]] FROM [[up]]
			WHERE EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = [[up]].[[id]]
					AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[data_source_id]] = '' AND [[page]].[[in_trash]] = 1)
				OR EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} AS [[row_trash]] WHERE [[row_trash]].[[row_id]] = [[up]].[[id]]
					AND [[row_trash]].[[workspace_id]] = {:workspaceId} AND [[row_trash]].[[deleting]] = 0)
				OR EXISTS (SELECT 1 FROM {{leafen_database_toolbar_template_state}} AS [[template_trash]]
					WHERE [[template_trash]].[[template_id]] = [[up]].[[id]] AND [[template_trash]].[[deleted_at]] != '')
				OR EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[source_row]] WHERE [[source_row]].[[id]] = [[up]].[[id]]
					AND [[source_row]].[[workspace_id]] = {:workspaceId} AND ` + dataSourceInTrashSQL("[[source_row]].[[data_source_id]]") + `)
		),
		[[below]] ([[asked]], [[id]]) AS MATERIALIZED (
			SELECT [[id]], [[id]] FROM [[trashed]]
			UNION
			SELECT [[below]].[[asked]], [[child]].[[id]] FROM [[below]]
			JOIN {{leafen_pages}} AS [[child]] ON [[child]].[[parent_id]] = [[below]].[[id]]
			UNION
			SELECT [[below]].[[asked]], [[row]].[[id]] FROM [[below]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[page_id]] = [[below]].[[id]]
			UNION
			SELECT [[below]].[[asked]], [[template]].[[id]] FROM [[below]]
			JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[page_id]] = [[below]].[[id]]
			UNION
			SELECT [[below]].[[asked]], [[row_trash]].[[row_id]] FROM [[below]]
			JOIN {{leafen_database_row_trash}} AS [[row_trash]] ON [[row_trash]].[[root_row_id]] = [[below]].[[id]]
				AND +[[row_trash]].[[workspace_id]] = {:workspaceId} AND +[[row_trash]].[[deleting]] = 0
		),
		[[page_hold]] ([[id]]) AS MATERIALIZED (` + holds(`[[hold_scope]].[[kind]] = 'page'`, `[[hold_scope]].[[target_id]]`) + `
			UNION SELECT [[moved_page]].[[page_id]] FROM ` + legalHoldMovedPagesSQL() + `),
		[[custodian_hold]] AS MATERIALIZED (` + holds(`[[hold_scope]].[[kind]] = 'custodian'`, `[[hold_scope]].[[target_id]] AS [[custodian]],
			[[hold]].[[notion_admin_version]], [[hold]].[[notion_admin_interaction_mask]],
			[[hold]].[[notion_admin_start_date]], [[hold]].[[notion_admin_end_date]]`) + `)
		SELECT [[trashed]].[[id]] FROM [[trashed]]
		WHERE {:whole} = 1
			OR EXISTS (` + holds(`(([[hold_scope]].[[kind]] = 'all' AND [[hold_scope]].[[target_id]] = '')
				OR ([[hold_scope]].[[kind]] = 'workspace' AND [[hold_scope]].[[target_id]] = [[hold_workspace]].[[id]]))`, `1`) + `)
			OR EXISTS (SELECT 1 FROM [[up]] WHERE [[up]].[[asked]] = [[trashed]].[[id]] AND [[up]].[[id]] IN (SELECT [[id]] FROM [[page_hold]]))
			OR EXISTS (SELECT 1 FROM [[below]] WHERE [[below]].[[asked]] = [[trashed]].[[id]] AND (
				[[below]].[[id]] IN (SELECT [[id]] FROM [[page_hold]])
				OR EXISTS (SELECT 1 FROM [[custodian_hold]]
					JOIN {{leafen_pages}} AS [[held_page]] ON [[held_page]].[[id]] = [[below]].[[id]]
					WHERE ` + legalHoldCustodianKeepsPageSQL("[[custodian_hold]]", "[[custodian_hold]].[[custodian]]", "[[held_page]]") + `)))
	`).Bind(dbx.Params{"workspaceId": workspaceID, "asked": string(encoded), "whole": wholeValue}).Column(&kept); err != nil {
		return nil, err
	}
	return keptAmong(asked, kept), nil
}
