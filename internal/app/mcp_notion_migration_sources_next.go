package app

import (
	"strconv"
	"strings"
)

// notionScopeSourcesNext is what leafen_notion_migration_sources says of the
// roots it lists, for query from cursor on, and what to do with them. A
// search none of whose titles hold its words lists none of what Notion's
// search gave (notion_import_scope_query.go).
func notionScopeSourcesNext(scope *notionImportScope, query, cursor string) string {
	next := "These are what the connection reaches at the top, the pages the person gave it in Notion: leafen_notion_migration_start takes all of them, and the one confirmation later names what moves. " +
		"When the person named only some pages or databases, those are the roots instead, which a query finds at any depth: the scan reads only them, and the page above them doesn't come, nor its body."
	top := query == "" && (cursor == "" || strings.HasPrefix(cursor, notionImportScopeTopCursor))
	switch {
	case notionScopeUnmatched(scope.Items, query) || query != "" && cursor == "" && len(scope.Items) == 0:
		// None, or other pages of the person's, none named: why, and the ways on.
		scope.Items = nil
		next = notionScopeUnmatchedNext
	case query != "" && len(scope.Items) == 0:
		next = "No title holds these words in what this call read."
	case !top:
		next = "These match the query at any depth. Start leafen_notion_migration_start with the ones the person named."
	case cursor != "" && len(scope.Items) == 0:
		next = "Nothing more is at the top: what the calls before gave is all of it, and leafen_notion_migration_start takes all of that, or the ones the person named."
	case cursor != "":
		next = "These are at the top too, beside what the calls before gave: leafen_notion_migration_start takes all of them together, or the ones the person named."
	}
	if !scope.HasMore {
		return next
	}
	// A search reads Notion's results to their end, or as far as one answer
	// may (searchRootsMatching): what is left may hold no matching title.
	if query != "" {
		return next + " Notion's search goes on past what this call read, its results holding other titles too: call again with the same query " +
			"and start_cursor set to next_cursor to read on; it gives only titles holding the words, maybe none."
	}
	if count, unplaced := notionScopeUnplacedOf(scope.NextCursor); unplaced {
		return "Notion hasn't said yet where " + strconv.Itoa(count) + " more pages and databases are, at the top or inside one that is, with which they come: " +
			"call again with start_cursor set to next_cursor for those at the top before leafen_notion_migration_start takes all of them, or choose from these."
	}
	return "More follow: call again with start_cursor set to next_cursor, or choose from these."
}
