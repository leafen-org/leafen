package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page deleted for good takes the database pages of the databases on it —
// a wiki's pages among them — and those of the databases on those, at every
// depth, with the pages under each: a page of a wiki or a database item holds
// databases and sub-pages as any page does. The deletion found the pages
// under the database pages of its own databases only, so a page under an
// item of a database on a wiki's page outlived the wiki's deletion and came
// back in the trash, as a page whose page above is gone; and it asked a
// legal hold of none of the database pages, so a hold on a page of a wiki
// kept nothing when the wiki was deleted for good (2026-12-02).

// pagePermanentDeleteDatabasePagesSQL is a WITH clause naming, as
// [[database_pages]], the database pages that go with the page {:parentId}
// of the workspace {:workspaceId}. Each step looks the rows up by the page
// they are on (+ keeps the workspace out, as the discovery's own query).
func pagePermanentDeleteDatabasePagesSQL() string {
	return `WITH RECURSIVE [[database_pages]] ([[id]]) AS (
			SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
			WHERE [[row]].[[page_id]] = {:parentId} AND +[[row]].[[workspace_id]] = {:workspaceId}
			UNION
			SELECT [[row]].[[id]] FROM [[database_pages]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[page_id]] = [[database_pages]].[[id]]
				AND +[[row]].[[workspace_id]] = {:workspaceId}
		)
		`
}

// assertNoLegalHoldOnDatabasePages refuses a page's or a database page's
// deletion while an active legal hold keeps it, one of the database pages or
// a template that go with it, as it refuses one that keeps a page under it. Those an
// active hold may keep are read by the holds' own scopes, and the
// organization decides of them; organizationID "" is read from the
// workspace when one is found. Without the organization module the page's
// own ask refuses it while any hold is active, and with no hold active in
// the workspace's organization there is nothing to read.
func assertNoLegalHoldOnDatabasePages(app core.App, workspaceID, organizationID, pageID string) error {
	target, err := databasePagesKeptByLegalHold(app, workspaceID, pageID)
	if err != nil || len(target.PageIDs) == 0 {
		return err
	}
	return assertNoLegalHoldOnHeldDatabasePages(app, organizationID, target)
}

// databasePagesKeptByLegalHold names those of the page and the database pages
// that go with it an active legal hold may keep; none while no hold is active
// in the workspace's organization.
func databasePagesKeptByLegalHold(app core.App, workspaceID, pageID string) (legalHoldDeletionTarget, error) {
	target := legalHoldDeletionTarget{WorkspaceID: workspaceID}
	if active, err := workspaceLegalHoldActive(app, workspaceID); err != nil || !active {
		return target, err
	}
	held := []string{}
	if err := app.DB().NewQuery(pagePermanentDeleteDatabasePagesSQL() + `
		SELECT {:parentId} AS [[id]] WHERE ` + legalHoldRetainsPageSQL("{:parentId}", "{:workspaceId}") + `
		UNION ALL
		SELECT * FROM (
			SELECT [[database_pages]].[[id]] FROM [[database_pages]]
			WHERE ` + legalHoldRetainsPageItselfSQL("[[database_pages]].[[id]]", "{:workspaceId}") + `
			ORDER BY [[database_pages]].[[id]] LIMIT {:limit}
		)
		UNION ALL
		SELECT * FROM (
			SELECT [[template]].[[id]] FROM (SELECT {:parentId} AS [[id]] UNION ALL SELECT [[id]] FROM [[database_pages]]) AS [[above]]
			CROSS JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[page_id]] = [[above]].[[id]]
			WHERE ` + legalHoldRetainsPageItselfSQL("[[template]].[[id]]", "{:workspaceId}") + `
			ORDER BY [[template]].[[id]] LIMIT {:limit}
		)
	`).Bind(dbx.Params{"parentId": pageID, "workspaceId": workspaceID, "limit": pageTreeLegalHoldScan}).Column(&held); err != nil {
		return target, err
	}
	target.PageIDs = held
	return target, nil
}

// assertNoLegalHoldOnHeldDatabasePages asks the organization of database
// pages a hold may keep (databasePagesKeptByLegalHold); organizationID "" is
// read from their workspace.
func assertNoLegalHoldOnHeldDatabasePages(app core.App, organizationID string, target legalHoldDeletionTarget) error {
	workspaceID := target.WorkspaceID
	if organizationID == "" {
		var err error
		if organizationID, err = loadLegalHoldWorkspaceOrganization(app, workspaceID); err != nil {
			return err
		}
	}
	return assertNoActiveLegalHoldForPermanentDelete(app, organizationID, target)
}
