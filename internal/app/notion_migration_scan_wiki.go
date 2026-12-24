package app

import "slices"

// A wiki is a database whose Home is a page of its own: its blocks are the
// wiki's children, listed by the wiki's ID (notion_import_wiki.go). The scan
// reads them as it reads a page's body, once the wiki's rows are read: the
// databases in the Home join the plan under the wiki, and its blocks and what
// can't come of them are counted, as the run brings them (2026-12-22: a wiki
// with a database in its Home was scanned as one database and moved as two,
// and no plan could name the second). The pages the Home lists are the wiki's
// own, its rows, and are counted there. Reading a Home costs a request, and
// one for each block in it that holds others.

// queueNotionMigrationWikiHome queues a wiki's Home, after its rows.
func queueNotionMigrationWikiHome(change *notionMigrationScanChange, database notionProviderObject) {
	if notionProviderIsWiki(database) {
		change.queue = append(change.queue, notionMigrationScanItem{Kind: "blocks", ID: database.ID, PageID: database.ID, WikiHome: true})
	}
}

// notionMigrationScannedRows are the rows a listing gives, as the run takes
// them (notionDatabaseRowSources): a wiki lists the full-page databases in it
// among its pages, which come as the databases its Home lists.
func notionMigrationScannedRows(rows []notionProviderObject) []notionProviderObject {
	return slices.DeleteFunc(slices.Clone(rows), func(row notionProviderObject) bool { return row.Object == "database" })
}
