package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A tier read from the index's rows is read a batch at a time as its matches
// are checked. Asked of the index, each batch asks the tier's match again
// from the last row on, and a word asked as its start has the index gather
// every row of every word of that start before it gives the first
// (workspace_search_row_sets.go): the start of a word hundreds of words
// share, kept to one small place by a filter, was gathered for hundreds of
// batches over as many calls, minutes at thirty thousand pages (2026-12-13).
// So a call asks the index a tier's first batch alone, which answers most
// searches, and reads what follows from the rows the tier's terms hold, each
// read once a call; one that passes over most matches (wholeRows), or a tier
// whose pages' words are partly apart, told by those rows
// (workspace_search_apart_rows.go), reads them from the start.

// workspaceSearchTierRead is what a call has read of a tier's rows.
type workspaceSearchTierRead struct {
	// asked is whether its first batch was asked of the index, ended whether
	// that batch was its last.
	asked, ended bool
	// whole is whether its rows are read whole, rows those, in order.
	whole bool
	rows  []int64
}

// rowsAfter is the next pages of a tier read from the index's rows after a
// row, up to n, with their titles, in the rows' order: those its base holds
// less what any of the others hold (rowsParts), with the tier's pages whose
// words are apart among them by their rows (apartOf). Each read of a call is
// after the one before it.
func (tiers workspaceSearchTiers) rowsAfter(tier, after int64, n int) ([]workspaceSearchTierRow, error) {
	read := tiers.tierRead[tier]
	if read == nil {
		read = &workspaceSearchTierRead{}
		tiers.tierRead[tier] = read
	}
	if read.ended {
		return nil, nil
	}
	if !read.whole {
		apart, err := tiers.apartOf(tier)
		if err != nil {
			return nil, err
		}
		if len(apart) == 0 && !read.asked && !tiers.wholeRows && !tiers.rows.readsApart(tier) {
			rows, err := tiers.askRows(tier, after, n)
			read.asked, read.ended = true, len(rows) < n
			return rows, err
		}
		rows, err := tiers.rows.without(tiers.rowsParts(tier))
		if err != nil {
			return nil, err
		}
		apartRows := make([]int64, 0, len(apart))
		for _, page := range apart {
			apartRows = append(apartRows, page.Row)
		}
		read.whole, read.rows = true, workspaceSearchRowsEither(rows, apartRows)
	}
	for at, _ := slices.BinarySearch(read.rows, after+1); at < len(read.rows); at += n {
		rows, err := tiers.rowsPages(read.rows[at:min(len(read.rows), at+n)])
		if err != nil || len(rows) > 0 {
			return rows, err
		}
	}
	return nil, nil
}

// askRows asks the index up to n of a tier's pages after a row.
func (tiers workspaceSearchTiers) askRows(tier, after int64, n int) ([]workspaceSearchTierRow, error) {
	match, others := tiers.rowsParts(tier)
	for _, other := range others {
		match = "(" + match + ") NOT (" + other + ")"
	}
	rows := []workspaceSearchTierRow{}
	// The index gives each match's row; its page and title are read beside
	// it, not from the index's copy of the page (schema_baseline.json).
	err := tiers.app.DB().NewQuery(`
		SELECT [[fts]].[[rowid]] AS [[row]], [[projection]].[[page_id]], [[projection]].[[title_folded]] AS [[title]]
		FROM {{leafen_search_pages_fts}} [[fts]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
			ON [[projection]].[[fts_row]] = [[fts]].[[rowid]]
		WHERE {{leafen_search_pages_fts}} MATCH {:match} AND [[fts]].[[rowid]] > {:after}
		ORDER BY [[fts]].[[rowid]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"match": workspaceSearchScopedMatch(tiers.workspaceID, match), "after": after, "limit": n,
	}).All(&rows)
	return rows, err
}

// rowsPages is the pages of some of the index's rows, with their titles, in
// the rows' order.
func (tiers workspaceSearchTiers) rowsPages(rows []int64) ([]workspaceSearchTierRow, error) {
	encoded, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	found := []workspaceSearchTierRow{}
	err = tiers.app.DB().NewQuery(`
		SELECT [[projection]].[[fts_row]] AS [[row]], [[projection]].[[page_id]], [[projection]].[[title_folded]] AS [[title]]
		FROM json_each({:rows}) [[matched]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
			ON [[projection]].[[fts_row]] = [[matched]].[[value]]
		ORDER BY [[projection]].[[fts_row]]
	`).Bind(dbx.Params{"rows": string(encoded)}).All(&found)
	return found, err
}
