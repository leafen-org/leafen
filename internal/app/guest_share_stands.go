package app

// guestShareStandsSQL says a share on the page aliased makes whom it names a
// guest where the page is: while the page is out of the trash with every page
// above it (pageOutOfTrashPathSQL), and a database's page for as long as it is
// out of the trash itself. Whoever has that page and not its database opens
// it by its own share though the page holding the database, or one above that,
// is in the trash, and their shared pages keep it (sharedDatabasePageIDs):
// a workspace that went from their list meanwhile left them the page's
// address and nowhere to find it, and their agent no way to it at all. A
// wiki's page and a template go to the trash with what holds them, as any page
// under a page does.
//
// It is one rule for everything that says who is a guest: their list of
// workspaces, a workspace's guests, and the pages named under each of them.
func guestShareStandsSQL(page string) string {
	return `(CASE WHEN ` + page + `.[[data_source_id]] != '' AND NOT ` + page + `.[[` + databaseTemplatePageField + `]]
			AND NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} [[guest_wiki]]
				WHERE [[guest_wiki]].[[id]] = ` + page + `.[[data_source_id]] AND [[guest_wiki]].[[wiki]] = 1)
		THEN NOT ` + pageInTrashSQL(page) + ` AND ` + pagePathUnfencedSQL(page+`.[[id]]`) + `
		ELSE ` + pageOutOfTrashPathSQL(page+`.[[id]]`) + ` END)`
}

// pagePathUnfencedSQL says no deletion has taken the page the expression
// names, nor a page above it, out of sight (pageOutsideDeletionFenceSQL),
// asked upward from the one page: for a list that asks it of few pages, where
// the other walks down from every page a deletion holds.
func pagePathUnfencedSQL(pageIDExpression string) string {
	return `NOT EXISTS (WITH RECURSIVE [[fence_walk]] ([[parent_id]], [[deletion_job_id]]) AS (
			SELECT ` + pageAncestryParentSQL("[[fence_page]]") + `, [[fence_page]].[[deletion_job_id]]
			FROM {{leafen_pages}} [[fence_page]] WHERE [[fence_page]].[[id]] = ` + pageIDExpression + `
			UNION
			SELECT ` + pageAncestryParentSQL("[[fence_page]]") + `, [[fence_page]].[[deletion_job_id]]
			FROM [[fence_walk]] JOIN {{leafen_pages}} [[fence_page]] ON [[fence_page]].[[id]] = [[fence_walk]].[[parent_id]]
			WHERE [[fence_walk]].[[parent_id]] != ''
		)
		SELECT 1 FROM [[fence_walk]] WHERE [[fence_walk]].[[deletion_job_id]] != '')`
}
