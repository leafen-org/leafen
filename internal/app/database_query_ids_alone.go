package app

// A Public API query answers a page of a hundred rows from all the rows it
// keeps, whose ids it collects first (collectNotionDataSourceRows). It asks
// for those ids alone, as many at once as it may keep. Read as a screen's
// pages are, each page worked out every row's values, formulas and rollups
// only for their ids to be taken, and a page is no longer than the formulas
// one turn evaluates: a table of twenty formulas gave five rows a turn, each
// turn reading the person's access and the source's properties again
// (2026-12-28: 4,000 such rows took 800 turns and 3.4 s of the first page).

// askingIDs is the reading asking for its rows' ids alone, up to `most` of
// them at once where nothing of the rows is worked out for them: in the
// source's order, and in an order evaluated whole (database_query_direct.go,
// database_query_evaluated.go). A query's job gives its results by the page.
func (mentions databaseQueryMentions) askingIDs(most int) databaseQueryMentions {
	mentions.idsAtOnce = most
	return mentions
}

// pageRows is how many rows one answer of the query holds.
func (mentions databaseQueryMentions) pageRows(input databaseQueryRequest) int {
	return max(input.Limit, mentions.idsAtOnce)
}

// databaseQueryIDsAlone is rows as their ids alone.
func databaseQueryIDsAlone(ids []string) []databaseQueryRow {
	rows := make([]databaseQueryRow, len(ids))
	for index, id := range ids {
		rows[index].ID = id
	}
	return rows
}
