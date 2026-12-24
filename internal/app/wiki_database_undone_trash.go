package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Undoing a wiki, or taking back a conversion that stopped, makes the wiki's
// pages pages again and sends the database that held them to the trash of
// deleted blocks (removeWikiDatabase): a version of the page from the wiki's
// days, and a view that links it, find it there for its 30 days. The person
// deleted no database, so the trash doesn't list one: its line named the page
// itself, and restoring it put an empty table on the page. One that still
// holds something written is listed like any other — a template, or a page —
// and so is one that came back since and that a person then deleted.

// undoneWikiDatabaseLeftEmpty reports whether a database in the trash of
// deleted blocks is what undoing its wiki left there, with no page and no
// template in it. The wiki job that took it away held its page then, so
// nothing else could have sent it there within that job's time.
func undoneWikiDatabaseLeftEmpty(app core.App, item deletedDatabase) (bool, error) {
	if !isWikiDatabaseBlockID(item.BlockID) || item.InPlace || item.InTrashedPage {
		return false, nil
	}
	var left bool
	err := app.DB().NewQuery(`
		SELECT EXISTS (
			SELECT 1 FROM {{leafen_wiki_mutations}} AS [[job]]
			WHERE [[job]].[[target_page_id]] = {:pageId} AND [[job]].[[operation]] IN ('convert', 'undo')
				AND [[job]].[[created_at]] <= {:deletedAt}
				AND ([[job]].[[completed_at]] = 0 OR [[job]].[[completed_at]] >= {:deletedAt})
		) AND NOT EXISTS (
			SELECT 1 FROM {{leafen_database_container_sources}} AS [[held]]
			WHERE [[held]].[[container_id]] = {:blockId} AND (
				EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]]
					WHERE ` + databaseSourceRowsSQL("[[row]]", "[[held]].[[data_source_id]]") + `)
				OR EXISTS (SELECT 1 FROM {{leafen_database_templates}} AS [[template]]
					WHERE [[template]].[[data_source_id]] = [[held]].[[data_source_id]]))
		)
	`).Bind(dbx.Params{"pageId": item.PageID, "deletedAt": item.DeletedAt, "blockId": item.BlockID}).Row(&left)
	return left, err
}
