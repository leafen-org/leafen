package app

import (
	"encoding/json"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Past the pages holding every keyword in their own words, a time sort
// lists those a search ranked by title finds besides (workspace_search_tiers.go),
// each in the first tier that lists it. The tiers read from the index's rows
// by their match — the pages holding a keyword of Korean by its morphemes,
// and those matching some keywords — it walks with the pages holding every
// keyword (workspace_search_time_order.go), each page by its tier's rule,
// when they are many; the rest it ranks whole — the pages found by their
// path, the form body tier's pages whose words are apart. Ranked whole, the
// pages matching some of two common words were most of a workspace, and a
// time sort of them took past a second on a small server at thirty
// thousand pages (2026-12-13).

// workspaceSearchTimeBeyond is what a time sort walks past the pages holding
// every keyword in their own words.
type workspaceSearchTimeBeyond struct {
	tiers workspaceSearchTiers
	// every is the index rows holding every keyword, listed by them first.
	every map[int64]bool
	// walked are the tiers walked, in order; rows, each one's index rows;
	// complete, the pages each leaves to another (completeOf).
	walked   []int64
	rows     []map[int64]bool
	complete []map[string]bool
	// listed are the pages ranked whole that a tier walked lists after: those
	// whose words are apart, and those found by their path.
	listed map[string]bool
}

// timeBeyond reads, for a time sort, the index rows of each tier past the
// pages holding every keyword that is read from them, and the other matches
// past those pages whole: the pages found by their path, the form body
// tier's pages whose words are apart, and, for several keywords, the pages
// holding some by their path alone. Keeping to titles, only the titles
// holding the keywords by their forms or holding some are read.
func (tiers workspaceSearchTiers) timeBeyond() (*workspaceSearchTimeBeyond, []workspaceSearchCandidate, error) {
	beyond := &workspaceSearchTimeBeyond{tiers: tiers, listed: map[string]bool{}}
	whole, lists, rowCount := []workspaceSearchCandidate{}, [][]int64{}, 0
	for tier := int64(workspaceSearchTierPath); tier <= tiers.last(); tier++ {
		if !tiers.reads(tier) {
			continue
		}
		if !workspaceSearchFormTier(tier) && !workspaceSearchSomeTier(tier) {
			path, err := tiers.pathMatches()
			if err != nil {
				return nil, nil, err
			}
			whole = append(whole, path.of(tier)...)
			continue
		}
		// The rows of its terms, each read once for the search.
		rows, err := tiers.rows.without(tiers.rowsParts(tier))
		if err != nil {
			return nil, nil, err
		}
		complete, _, err := tiers.completeOf(tier)
		if err != nil {
			return nil, nil, err
		}
		apart, err := tiers.apartOf(tier)
		if err != nil {
			return nil, nil, err
		}
		for _, page := range apart {
			if tiers.keeps(page.PageID, page.Title, complete) {
				whole = append(whole, workspaceSearchCandidate{PageID: page.PageID, Score: tier, Row: page.Row})
			}
		}
		beyond.walked, beyond.complete, lists, rowCount = append(beyond.walked, tier), append(beyond.complete, complete), append(lists, rows), rowCount+len(rows)
	}
	// Few such rows are ranked whole with the rest, as a tier read whole
	// lists them, and none walked: walked, the pages holding every keyword
	// were read again with them, longer than ranking the few.
	if rowCount <= workspaceSearchTimeWalkFrom {
		for index, tier := range beyond.walked {
			found, err := tiers.rowsWhole(tier, lists[index], beyond.complete[index])
			if err != nil {
				return nil, nil, err
			}
			whole = append(whole, found...)
		}
		sort.SliceStable(whole, func(left, right int) bool { return whole[left].Score < whole[right].Score })
		beyond.walked, beyond.complete = nil, nil
		return beyond, whole, nil
	}
	for _, rows := range lists {
		set := make(map[int64]bool, len(rows))
		for _, row := range rows {
			set[row] = true
		}
		beyond.rows = append(beyond.rows, set)
	}
	// What is ranked whole in a tier up to those walked lists a page they hold
	// first: a page found by its path, or one whose words are apart.
	for _, candidate := range whole {
		if len(beyond.walked) > 0 && candidate.Score <= beyond.walked[len(beyond.walked)-1] {
			beyond.listed[candidate.PageID] = true
		}
	}
	return beyond, whole, nil
}

// rowsWhole is a tier read from the index's rows, given them, whole, in
// their order: the pages of the rows the tier keeps (keeps).
func (tiers workspaceSearchTiers) rowsWhole(tier int64, rows []int64, complete map[string]bool) ([]workspaceSearchCandidate, error) {
	found, err := tiers.rowsPages(rows)
	if err != nil {
		return nil, err
	}
	matches := make([]workspaceSearchCandidate, 0, len(found))
	for _, row := range found {
		if tiers.keeps(row.PageID, row.Title, complete) {
			matches = append(matches, workspaceSearchCandidate{PageID: row.PageID, Score: tier, Row: row.Row})
		}
	}
	return matches, nil
}

// walks is whether a time sort walks tiers past the pages holding every keyword.
func (beyond *workspaceSearchTimeBeyond) walks() bool {
	return beyond != nil && len(beyond.walked) > 0
}

// listedAs is the tier past the words a page of a row the walk reads is
// listed in, the first that lists it, or -1 for one holding every keyword in
// its own words, listed by them; found is false for a page no tier walked
// lists — one listed before them, or one each leaves to another.
func (beyond *workspaceSearchTimeBeyond) listedAs(row int64, pageID, title string) (tier int64, found bool) {
	if !beyond.walks() || beyond.every[row] {
		return -1, true
	}
	if beyond.listed[pageID] {
		return 0, false
	}
	for index, walked := range beyond.walked {
		if beyond.rows[index][row] && beyond.tiers.keeps(pageID, title, beyond.complete[index]) {
			return walked, true
		}
	}
	return 0, false
}

// rowsWalked is the index rows the walk reads, in order and as a JSON list:
// those holding every keyword and those of each tier walked.
func (beyond *workspaceSearchTimeBeyond) rowsWalked() ([]int64, string, error) {
	all := make([]int64, 0, len(beyond.every))
	for row := range beyond.every {
		all = append(all, row)
	}
	for _, rows := range beyond.rows {
		for row := range rows {
			if !beyond.every[row] {
				all = append(all, row)
			}
		}
	}
	slices.Sort(all)
	all = slices.Compact(all)
	encoded, err := json.Marshal(all)
	return all, string(encoded), err
}

// unwalked leaves out, of matches ranked whole after the tiers walked, the
// pages a tier walked lists first, by their index rows.
func (beyond *workspaceSearchTimeBeyond) unwalked(candidates []workspaceSearchCandidate) ([]workspaceSearchCandidate, error) {
	if !beyond.walks() {
		return candidates, nil
	}
	after := []string{}
	for _, candidate := range candidates {
		if !beyond.listed[candidate.PageID] && candidate.Score > beyond.walked[len(beyond.walked)-1] {
			after = append(after, candidate.PageID)
		}
	}
	if len(after) == 0 {
		return candidates, nil
	}
	encoded, err := json.Marshal(after)
	if err != nil {
		return nil, err
	}
	rows := []workspaceSearchTierRow{}
	if err := beyond.tiers.app.DB().NewQuery(`
		SELECT [[fts_row]] AS [[row]], [[page_id]], [[title_folded]] AS [[title]] FROM {{leafen_search_pages}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	walked := map[string]bool{}
	for _, row := range rows {
		if tier, found := beyond.listedAs(row.Row, row.PageID, row.Title); found && tier >= 0 {
			walked[row.PageID] = true
		}
	}
	return slices.DeleteFunc(candidates, func(candidate workspaceSearchCandidate) bool {
		return walked[candidate.PageID] && candidate.Score > beyond.walked[len(beyond.walked)-1]
	}), nil
}
