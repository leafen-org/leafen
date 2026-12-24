package app

// A database that takes no more sources of a kind (database_source_history.go)
// says so in the words of whoever asked: a content change names the block to
// make instead, the Notion-compatible API and an agent's tools their own way
// to put the view or the source beside it. None names the source, which its
// asker may not be able to open.

// notionDatabaseSourcesWays are what the Notion-compatible API offers
// instead, by the refusal's code.
var notionDatabaseSourcesWays = map[string]string{
	errorCodeGraphOwnSourcesOnly: "send create_database instead of database_id or view_id, with the page as its parent and, to go right below, " +
		"position after_block with this database's block; a page that is a full-page database holds nothing else, so make another page for it",
	errorCodeGraphNoMoreOwnSources: "make it with POST /v1/databases, in a database of its own",
}

// mcpDatabaseSourcesWays are what an agent's tools offer instead.
var mcpDatabaseSourcesWays = map[string]string{
	errorCodeGraphOwnSourcesOnly: "give notion-create-view parent_page_id, the page, instead of database_id or dashboard_view_id: the view goes in a " +
		"linked view of its own on it; a page that is a full-page database holds nothing else, so make a page for it with notion-create-pages first",
	errorCodeGraphNoMoreOwnSources: "make it with notion-create-database, in a database of its own",
}

// databaseSourcesWay is a refusal's reason, as ways says it for these.
func databaseSourcesWay(refusal *graphRequestError, ways map[string]string) string {
	if way, known := ways[refusal.code]; known {
		return way
	}
	return refusal.reason
}
