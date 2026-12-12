package app

// A wiki is a database whose pages are its data source's pages, and they
// keep the place they have as pages: a page of a wiki sits
// under the page above it in the wiki, or under the wiki's own page, for its
// ancestry, its place in that page's body and the sidebar. A data source
// marked as a wiki's is what makes its pages sit so; other database pages sit
// under the page holding their database and stay out of the sidebar.

// pageWikiParentSQL names the page a page of a wiki sits under for the page
// record aliased: the page above it in the wiki, or the wiki's own page. It
// is NULL for a page outside wikis.
func pageWikiParentSQL(alias string) string {
	return `(SELECT CASE WHEN COALESCE([[wiki_row]].[[subitem_parent_id]], '') != '' THEN [[wiki_row]].[[subitem_parent_id]]
			ELSE [[wiki_source]].[[page_id]] END
		FROM {{leafen_data_sources}} AS [[wiki_source]]
		LEFT JOIN {{leafen_database_rows}} AS [[wiki_row]] ON [[wiki_row]].[[id]] = ` + alias + `.[[id]]
		WHERE [[wiki_source]].[[id]] = ` + alias + `.[[data_source_id]] AND [[wiki_source]].[[wiki]] = 1)`
}

// pageTreeParentSQL names the page the page record aliased sits under in the
// page tree: the page above it in its wiki for a page of a wiki, else its
// parent.
func pageTreeParentSQL(alias string) string {
	return `COALESCE(` + pageWikiParentSQL(alias) + `, ` + alias + `.[[parent_id]])`
}

// The same places read downward: a wiki's pages right under a page are the
// rows at its wiki's top when the page is the wiki's own, and the rows under
// it when it is a page of a wiki — found by their place in their database
// (idx_leafen_database_rows_subitem_order). Every reader that walks the page
// tree down goes through these, as every one that climbs it goes through
// pageTreeParentSQL: the shared pages' walk (bootstrap_shared_wiki_step.go),
// an app's page-children listing (page_children_wiki.go) and the pages under
// a moved page that an open sidebar reads again (pagesUnder).

// wikiTopRowsJoinSQL joins, after a wiki's data source [[wiki_source]], its
// rows at the wiki's top as [[wiki_row]].
const wikiTopRowsJoinSQL = `
			JOIN {{leafen_database_rows}} [[wiki_row]] INDEXED BY [[idx_leafen_database_rows_subitem_order]]
				ON [[wiki_row]].[[owner]] = [[wiki_source]].[[owner]] AND [[wiki_row]].[[page_id]] = [[wiki_source]].[[page_id]]
				AND [[wiki_row]].[[data_source_id]] = [[wiki_source]].[[id]] AND [[wiki_row]].[[subitem_parent_id]] = ''`

// wikiSubRowsJoinSQL joins, after a row [[wiki_parent]], its wiki's data
// source as [[wiki_source]] when it is a wiki's, and the rows right under it
// as [[wiki_row]].
const wikiSubRowsJoinSQL = `
			JOIN {{leafen_data_sources}} [[wiki_source]] ON [[wiki_source]].[[id]] = [[wiki_parent]].[[data_source_id]]
				AND [[wiki_source]].[[wiki]] = 1
			JOIN {{leafen_database_rows}} [[wiki_row]] INDEXED BY [[idx_leafen_database_rows_subitem_order]]
				ON [[wiki_row]].[[owner]] = [[wiki_parent]].[[owner]] AND [[wiki_row]].[[page_id]] = [[wiki_parent]].[[page_id]]
				AND [[wiki_row]].[[data_source_id]] = [[wiki_parent]].[[data_source_id]]
				AND [[wiki_row]].[[subitem_parent_id]] = [[wiki_parent]].[[id]]`

// pageWikiChildIDsSQL selects the IDs of the wiki pages that sit right under
// a page, given by an SQL expression: none for a page that holds no wiki and
// is no wiki's page.
func pageWikiChildIDsSQL(parent string) string {
	return `
			SELECT [[wiki_row]].[[id]] FROM {{leafen_data_sources}} [[wiki_source]] INDEXED BY [[idx_leafen_data_sources_page_id_lookup]]` +
		wikiTopRowsJoinSQL + `
			WHERE [[wiki_source]].[[page_id]] = ` + parent + ` AND [[wiki_source]].[[wiki]] = 1
			UNION ALL
			SELECT [[wiki_row]].[[id]] FROM {{leafen_database_rows}} [[wiki_parent]]` +
		wikiSubRowsJoinSQL + `
			WHERE [[wiki_parent]].[[id]] = ` + parent
}

// wikiRowSQL holds when the page record aliased is a page of a wiki.
func wikiRowSQL(alias string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[wiki_row_source]]
		WHERE [[wiki_row_source]].[[id]] = ` + alias + `.[[data_source_id]] AND [[wiki_row_source]].[[wiki]] = 1)`
}
