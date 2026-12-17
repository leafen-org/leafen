package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search asks the index what the same terms hold again and again: the
// pages holding every keyword, those holding some less those, the pages a
// title above holds a keyword for, whether a found page still holds one. A
// word asked as its start ("who"*) has the index gather every row of every
// word of that start in full before it answers (internal/searchengine/held.go),
// each time it is asked: the start of a word being typed, held by hundreds
// of the index's words, was gathered a dozen times in one search, most of
// seven seconds on a small server at thirty thousand pages (2026-12-13). So
// a search reads the page rows each of its terms holds once, and what it
// asks of several — all of them, one of them, less those holding others —
// from those rows (workspaceSearchMatch.joinedOf).

// workspaceSearchRowSets is the workspace's page rows a search's terms hold,
// each term's read once, in order.
type workspaceSearchRowSets struct {
	app         core.App
	workspaceID string
	match       workspaceSearchMatch
	held        map[string][]int64
	// heldApart is, by term, the pages whose words are apart that hold it in
	// a chunk, apartRead those pages (workspace_search_apart_rows.go).
	heldApart map[string]map[string]bool
	apartRead *workspaceSearchApartRows
	// spent is how long the call took to read what one that goes on reads
	// again (timed), timing whether it is reading it now.
	spent  time.Duration
	timing bool
}

func newWorkspaceSearchRowSets(app core.App, workspaceID string, match workspaceSearchMatch) *workspaceSearchRowSets {
	return &workspaceSearchRowSets{
		app: app, workspaceID: workspaceID, match: match, held: map[string][]int64{}, heldApart: map[string]map[string]bool{},
	}
}

// timed counts the time until what it returns is called as spent reading
// what a call that goes on reads again: the rows its terms hold, the pages
// found by their paths, those holding its joined runs.
func (sets *workspaceSearchRowSets) timed() func() {
	if sets.timing {
		return func() {}
	}
	began := time.Now()
	sets.timing = true
	return func() { sets.timing, sets.spent = false, sets.spent+time.Since(began) }
}

// checking starts counting how long a call checks matches, less what it
// spends reading: a call checks for its budget, and for as long as that
// reading took at least, so most of a search of many calls isn't the same
// rows read again (2026-12-13: a filter keeping two pages of thirty thousand
// read them five hundred times over).
func (sets *workspaceSearchRowSets) checking() func() time.Duration {
	began, before := time.Now(), sets.spent
	return func() time.Duration { return time.Since(began) - (sets.spent - before) }
}

// term is the workspace's page rows holding a term as a match asks it, read
// once; with no term, every page row. The chunks' rows of the pages whose
// words are apart are read with them (heldApart).
func (sets *workspaceSearchRowSets) term(expression string) ([]int64, error) {
	if rows, read := sets.held[expression]; read {
		return rows, nil
	}
	defer sets.timed()()
	match := workspaceSearchScopedMatch(sets.workspaceID, expression)
	chunks := map[int64]string{}
	if expression != "" {
		apart, err := sets.apartRows()
		if err != nil {
			return nil, err
		}
		if apart.scope != "" {
			chunks = apart.chunks
			match = "(" + workspaceSearchScopedMatch(sets.workspaceID, "") + " OR " + apart.scope + ") AND (" + expression + ")"
		}
	}
	var encoded string
	if err := sets.app.DB().NewQuery(`
		SELECT COALESCE(json_group_array([[rowid]]), '[]')
		FROM {{leafen_search_pages_fts}} WHERE {{leafen_search_pages_fts}} MATCH {:match}
	`).Bind(dbx.Params{"match": match}).Row(&encoded); err != nil {
		return nil, err
	}
	rows := []int64{}
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		return nil, err
	}
	slices.Sort(rows)
	rows = slices.Compact(rows)
	if len(chunks) > 0 {
		inChunks := map[string]bool{}
		rows = slices.DeleteFunc(rows, func(row int64) bool {
			page, chunk := chunks[row]
			if chunk {
				inChunks[page] = true
			}
			return chunk
		})
		sets.heldApart[expression] = inChunks
	}
	sets.held[expression] = rows
	return rows, nil
}

// rows is the workspace's page rows holding an expression of the search:
// the rows its terms hold, joined as the expression joins them
// (workspaceSearchMatch.joinedOf), or else the expression's own.
func (sets *workspaceSearchRowSets) rows(expression string) ([]int64, error) {
	all, some, or, joined := sets.match.joinedOf(expression)
	if !joined {
		return sets.term(expression)
	}
	var held []int64
	for index, term := range all {
		rows, err := sets.term(term)
		if err != nil {
			return nil, err
		}
		if index == 0 {
			held = rows
		} else {
			held = workspaceSearchRowsBoth(held, rows)
		}
	}
	if len(some) > 0 {
		var one []int64
		for _, term := range some {
			rows, err := sets.term(term)
			if err != nil {
				return nil, err
			}
			one = workspaceSearchRowsEither(one, rows)
		}
		if len(all) == 0 {
			held = one
		} else {
			held = workspaceSearchRowsBoth(held, one)
		}
	}
	if or != "" {
		rows, err := sets.term(or)
		if err != nil {
			return nil, err
		}
		held = workspaceSearchRowsEither(held, rows)
	}
	return held, nil
}

// without is the workspace's page rows holding an expression less those
// holding any of others (rows).
func (sets *workspaceSearchRowSets) without(expression string, others []string) ([]int64, error) {
	held, err := sets.rows(expression)
	if err != nil {
		return nil, err
	}
	for _, other := range others {
		if len(held) == 0 {
			break
		}
		rows, err := sets.rows(other)
		if err != nil {
			return nil, err
		}
		held = workspaceSearchRowsLess(held, rows)
	}
	return held, nil
}

// holding is which of some found pages hold one of the search's keywords by
// the rows it read of them already, each found by its own row, whose passage
// takes no snippet (workspaceSearchPreviewSQL): such a page is read by its
// row, not asked of the index again. Before every keyword's rows are read,
// none.
func (sets *workspaceSearchRowSets) holding(pageIDs []string) (map[string]bool, error) {
	holding := map[string]bool{}
	if sets == nil || len(pageIDs) == 0 || len(sets.match.AnyTerms) == 0 {
		return holding, nil
	}
	var held []int64
	for _, term := range sets.match.AnyTerms {
		rows, read := sets.held[term]
		if !read {
			return holding, nil
		}
		held = workspaceSearchRowsEither(held, rows)
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	found := []workspaceSearchTierRow{}
	if err := sets.app.DB().NewQuery(`
		SELECT [[fts_row]] AS [[row]], [[page_id]] FROM {{leafen_search_pages}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND ([[chunked]] OR length([[body]]) > {:snippetBodyRunes})
	`).Bind(dbx.Params{"ids": string(encoded), "snippetBodyRunes": workspaceSearchSnippetBodyRunes}).All(&found); err != nil {
		return nil, err
	}
	for _, row := range found {
		if workspaceSearchRowsHas(held, row.Row) {
			holding[row.PageID] = true
		}
	}
	return holding, nil
}

// workspaceSearchRowsBoth is the rows in both of two ordered lists, in order.
func workspaceSearchRowsBoth(left, right []int64) []int64 {
	both := make([]int64, 0, min(len(left), len(right)))
	for l, r := 0, 0; l < len(left) && r < len(right); {
		switch {
		case left[l] < right[r]:
			l++
		case left[l] > right[r]:
			r++
		default:
			both = append(both, left[l])
			l, r = l+1, r+1
		}
	}
	return both
}

// workspaceSearchRowsEither is the rows in either of two ordered lists, in order.
func workspaceSearchRowsEither(left, right []int64) []int64 {
	either := make([]int64, 0, max(len(left), len(right)))
	l, r := 0, 0
	for l < len(left) && r < len(right) {
		switch {
		case left[l] < right[r]:
			either, l = append(either, left[l]), l+1
		case left[l] > right[r]:
			either, r = append(either, right[r]), r+1
		default:
			either, l, r = append(either, left[l]), l+1, r+1
		}
	}
	either = append(either, left[l:]...)
	return append(either, right[r:]...)
}

// workspaceSearchRowsLess is the rows of an ordered list not in another, in order.
func workspaceSearchRowsLess(rows, out []int64) []int64 {
	less := make([]int64, 0, len(rows))
	o := 0
	for _, row := range rows {
		for o < len(out) && out[o] < row {
			o++
		}
		if o < len(out) && out[o] == row {
			continue
		}
		less = append(less, row)
	}
	return less
}

// workspaceSearchRowsHas is whether an ordered list holds a row.
func workspaceSearchRowsHas(rows []int64, row int64) bool {
	_, found := slices.BinarySearch(rows, row)
	return found
}
