package app

// A wiki's pages are its data source's pages, each the page of its row and
// so with its data source for its parent, while it sits in the page tree
// under the page above it in the wiki, or under the wiki's own page
// (wiki_parent_schema.go). The walk down from a page shared with a person
// (bootstrapSharedWalkSQL) goes on through those places too: a wiki shared
// with them shows its pages under it in their sidebar, and a wiki's page
// shared with them the wiki's pages under that one, as the sidebar
// lists a shared page's pages under it — where a walk through parents alone
// stopped at the wiki's page and the sidebar said there was nothing in it,
// though each page under it opened for them. Rows are found by their place
// in their database, the index of a row's pages under another
// (idx_leafen_database_rows_subitem_order), from the page reached.

// bootstrapSharedWikiStepsSQL selects, after the walk's names, the wiki's
// pages right under a page the walk reaches (shared_pages): at the top of a
// wiki whose page it is, and under it when it is a page of a wiki; each one
// the walk goes on to as it does a sub-page (bootstrapSharedStepSQL).
var bootstrapSharedWikiStepsSQL = `
			SELECT [[child]].[[id]], [[child]].[[workspace]]
			FROM [[shared_pages]]
			JOIN {{leafen_data_sources}} [[wiki_source]] INDEXED BY [[idx_leafen_data_sources_page_id_lookup]]
				ON [[wiki_source]].[[page_id]] = [[shared_pages]].[[id]] AND [[wiki_source]].[[wiki]] = 1` +
	wikiTopRowsJoinSQL + `
			JOIN {{leafen_pages}} [[child]] ON [[child]].[[id]] = [[wiki_row]].[[id]]
				AND [[child]].[[workspace]] = [[shared_pages]].[[workspace]]
			WHERE ` + bootstrapSharedStepSQL("[[child]]") + `
			UNION
			SELECT [[child]].[[id]], [[child]].[[workspace]]
			FROM [[shared_pages]]
			JOIN {{leafen_database_rows}} [[wiki_parent]] ON [[wiki_parent]].[[id]] = [[shared_pages]].[[id]]` +
	wikiSubRowsJoinSQL + `
			JOIN {{leafen_pages}} [[child]] ON [[child]].[[id]] = [[wiki_row]].[[id]]
				AND [[child]].[[workspace]] = [[shared_pages]].[[workspace]]
			WHERE ` + bootstrapSharedStepSQL("[[child]]")
