package app

// A legal hold set on a page keeps the page and every page under it: its
// sub-pages, and the items and templates of the databases on it with the
// pages, and the databases, under each. Which that is, is asked upward from
// the page in question, by the one rule of what is above a page
// (pageAncestryParentSQL) — a database item's or a template's is the page
// holding its database — here alone: every check before a permanent deletion,
// the trash's and the 30 days' ends and what a retention sweep keeps go by
// it. Each compared the page's own ID only, so a hold on a database kept its
// page and none of its rows, and one on a page none of its sub-pages: moved
// to the trash and deleted for good on their own, they were gone from the
// server while the hold said it kept them (2026-12-28).

// legalHoldPagePathSQL is a WITH clause naming, as [[held_path]] (id), the
// pages the seed (a SELECT of page IDs) gives and every page above each. The
// seed may name a column of the query around it, qualified by its alias.
func legalHoldPagePathSQL(seed string) string {
	return `WITH RECURSIVE [[held_path]] ([[id]]) AS (
			` + seed + `
			UNION
			SELECT ` + pageAncestryParentSQL("[[path_page]]") + ` FROM [[held_path]]
			CROSS JOIN {{leafen_pages}} AS [[path_page]] ON [[path_page]].[[id]] = [[held_path]].[[id]]
		) `
}

// legalHoldPageScopeKeepsSQL is true, in SQL, while an active hold of the
// organization (organization, an SQL value) set on pages keeps the page
// (pageID, an SQL value): set on it, or on a page it is under — or while any
// hold does that kept it, or one it is under, where that was
// (legal_hold_moved_pages.go). The pages above are looked for only while the
// organization has a hold on pages or there is such a page, and each is then
// one lookup of its scopes, however many.
func legalHoldPageScopeKeepsSQL(pageID, organization string) string {
	return `((EXISTS (SELECT 1 FROM ` + legalHoldPageScopesSQL(organization, "") + `) OR ` + anyLegalHoldMovedPageSQL + `)
		AND EXISTS (` + legalHoldPageScopeHoldsSQL("1", pageID, organization) + `))`
}

// legalHoldPageScopeHoldsSQL is a SELECT of a column for each active hold set
// on pages that keeps the page, or that kept it where it was, [[path_hold]]
// the hold: the one way legalHoldPageScopeKeepsSQL asks whether there is any,
// and what a record kept for a hold is kept for (held_comments.go) names them by.
func legalHoldPageScopeHoldsSQL(column, pageID, organization string) string {
	return legalHoldPagePathSQL("SELECT "+pageID) + `SELECT ` + column + ` FROM [[held_path]]
			CROSS JOIN ` + legalHoldPageScopesSQL(organization, " AND [[path_scope]].[[target_id]] = [[held_path]].[[id]]") + `
			UNION ALL
			SELECT ` + column + ` FROM [[held_path]]
			CROSS JOIN {{` + legalHoldMovedPagesTable + `}} AS [[path_moved]] ON [[path_moved]].[[page_id]] = [[held_path]].[[id]]
			CROSS JOIN {{leafen_organization_legal_holds}} AS [[path_hold]] ON [[path_hold]].[[id]] = [[path_moved]].[[hold_id]]
				AND [[path_hold]].[[status]] = 'active'`
}

// legalHoldPageScopesSQL is what follows FROM to read the organization's
// active holds set on pages, by the page (target, a condition) or all of them.
func legalHoldPageScopesSQL(organization, target string) string {
	return `{{leafen_organization_legal_hold_scopes}} AS [[path_scope]]
			CROSS JOIN {{leafen_organization_legal_holds}} AS [[path_hold]] ON [[path_hold]].[[id]] = [[path_scope]].[[hold_id]]
				AND [[path_hold]].[[organization_id]] = [[path_scope]].[[organization_id]]
			WHERE [[path_scope]].[[organization_id]] = ` + organization + ` AND [[path_scope]].[[kind]] = 'page'` + target + `
				AND [[path_hold]].[[status]] = 'active'`
}

// legalHoldPageTreeSQL is a WITH clause naming, as [[held_tree]] (id), the
// pages the seed (a SELECT of page IDs) gives with everything under each, the
// same steps the other way: sub-pages, and the items and templates of the
// databases on them.
func legalHoldPageTreeSQL(seed, workspaceID string) string {
	under := func(table, above, workspace string) string {
		return `
			UNION
			SELECT [[under]].[[id]] FROM [[held_tree]]
			CROSS JOIN {{` + table + `}} AS [[under]] ON [[under]].[[` + above + `]] = [[held_tree]].[[id]]
				AND +[[under]].[[` + workspace + `]] = ` + workspaceID
	}
	return `WITH RECURSIVE [[held_tree]] ([[id]]) AS (
			` + seed + under("leafen_pages", "parent_id", "workspace") +
		under("leafen_database_rows", "page_id", "workspace_id") +
		under("leafen_database_templates", "page_id", "workspace_id") + `
		) `
}

// legalHoldKeepsDatabaseItemsSQL is true, in SQL, while an active hold set on
// pages or people keeps an item or a template of the data sources (sources, a
// JSON array), or something under one: their database can't go without it. A
// hold on the page holding the database is asked of that page.
func legalHoldKeepsDatabaseItemsSQL(sources, workspaceID string) string {
	return `((EXISTS (SELECT 1 FROM {{leafen_organization_legal_hold_scopes}} AS [[items_scope]]
			CROSS JOIN {{leafen_organization_legal_holds}} AS [[items_hold]] ON [[items_hold]].[[id]] = [[items_scope]].[[hold_id]]
				AND [[items_hold]].[[organization_id]] = [[items_scope]].[[organization_id]]
			WHERE [[items_scope]].[[organization_id]] = ` + workspaceOrganizationSQL(workspaceID) + `
				AND [[items_scope]].[[kind]] IN ('page', 'custodian') AND [[items_hold]].[[status]] = 'active') OR ` + anyLegalHoldMovedPageSQL + `)
		AND EXISTS (` + legalHoldPageTreeSQL(databasePagesOfSQL(sources), workspaceID) + `SELECT 1 FROM [[held_tree]]
			WHERE ` + legalHoldRetainsPageItselfSQL("[[held_tree]].[[id]]", workspaceID) + `))`
}
