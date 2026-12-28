package app

// A page of a wiki exported with its sub-pages takes the pages of the wiki
// under it, as a page takes its sub-pages: a wiki's pages are the pages
// under one another, and an export of one with its sub-pages writes them
// in its folder ("Parent doc <id>.md", "Parent doc/Child doc <id>.md" and
// "Parent doc/Child doc/Grand doc <id>.md", each with its properties, its
// line linking to the file in its folder). A page of a wiki sits under its
// data source, its place in the wiki its row's (wiki_parent_schema.go), so
// the walk down a page's sub-pages by their parent, and the rows of the
// databases on it, took none: the page went out alone (2026-12-02). Taken
// without its database, each is a database page of its own, its properties
// and its body, in the folder of the page above it.

// workspaceExportWikiSubPagesSQL is the arm of a page export's walk down that
// takes the wiki pages right under a page it looks under ([[above]]) when
// that is a page of a wiki — a wiki's own page takes its pages as its
// database's rows already — as database pages; "" when the export doesn't
// take them (take: a readable export of sub-pages).
func workspaceExportWikiSubPagesSQL(take bool) string {
	if !take {
		return ""
	}
	return `
			UNION ALL
			SELECT [[above]].[[key]] AS [[above]], [[page]].[[id]], [[page]].[[created]], TRUE AS [[row_page]]
			FROM json_each({:above}) AS [[above]]
			CROSS JOIN {{leafen_database_rows}} AS [[wiki_parent]]` + wikiSubRowsJoinSQL + `
			JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[wiki_row]].[[id]]
			WHERE [[wiki_parent]].[[id]] = json_extract([[above]].[[value]], '$[0]') AND ` + workspaceExportScopeAfterSQL + ` AND [[wiki_row]].[[workspace_id]] = {:workspaceId}
				AND [[wiki_row]].[[owner]] = {:ownerId} AND ` + pageWithoutOwnDeletionFenceSQL("[[page]].[[id]]")
}

// workspaceExportRootWikiPageSQL reports whether the row the expression names
// is a page of the wiki a page export's root database page is a page of, as
// only the walk down from that root takes one (workspaceExportWikiSubPagesSQL).
func workspaceExportRootWikiPageSQL(rowID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_workspace_export_scope_pages}} AS [[wiki_root]]
		JOIN {{leafen_pages}} AS [[wiki_root_page]] ON [[wiki_root_page]].[[id]] = [[wiki_root]].[[page_id]]
		JOIN {{leafen_pages}} AS [[wiki_page]] ON [[wiki_page]].[[id]] = ` + rowID + `
		WHERE [[wiki_root]].[[job_id]] = {:jobId} AND [[wiki_root]].[[is_root]] AND [[wiki_root]].[[row_page]]
			AND [[wiki_page]].[[data_source_id]] = [[wiki_root_page]].[[data_source_id]]
			AND EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[root_wiki]]
				WHERE [[root_wiki]].[[id]] = [[wiki_root_page]].[[data_source_id]] AND [[root_wiki]].[[wiki]] = 1))`
}

// pageExportRows are the database pages a page export takes without their
// database: its root, when it is one, and the pages of its wiki under it,
// each after the page above it, in their order in the wiki.
func (document *workspaceExportDocument) pageExportRows() []*workspaceExportDocRow {
	root := document.RowByID[document.Payload.Scope.TargetID]
	if root == nil || document.DataSources[root.DataSourceID] != nil {
		return []*workspaceExportDocRow{}
	}
	under := map[string][]*workspaceExportDocRow{}
	for _, row := range document.Rows[root.DataSourceID] {
		if row.ParentRowID != "" && row.ID != root.ID {
			under[row.ParentRowID] = append(under[row.ParentRowID], row)
		}
	}
	rows, taken := []*workspaceExportDocRow{}, map[string]bool{}
	var take func(row *workspaceExportDocRow)
	take = func(row *workspaceExportDocRow) {
		if taken[row.ID] {
			return
		}
		taken[row.ID] = true
		rows = append(rows, row)
		for _, child := range under[row.ID] {
			take(child)
		}
	}
	take(root)
	return rows
}

// rowFolderUnder is the folder a page export's database page goes in: that
// of the page of its wiki above it, placed before it (pageExportRows), with
// folders; else the export's top.
func (document *workspaceExportDocument) rowFolderUnder(row *workspaceExportDocRow, top string) string {
	if document.Payload.Scope.Kind != workspaceExportScopePage || row.ID == document.Payload.Scope.TargetID {
		return top
	}
	if above := document.RowByID[row.ParentRowID]; above != nil && above.Path != "" && above.Folder != "" {
		return above.Folder
	}
	return top
}
