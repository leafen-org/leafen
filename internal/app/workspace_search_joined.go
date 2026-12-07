package app

import (
	"encoding/json"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
)

// Words written joined, with no space between them — "11/23", "2026-11-23",
// "11.23", "257-97" — are words of their own to the index, each found as any
// keyword is (workspace_search_keywords.go), but the pages holding such a run
// as written come first: Notion's search lists for "11/23" the pages holding
// 11 and 23 side by side in that order, a mark or a space between
// ("2026/11/23", "11-23", "11.23", "11 23", "11/23/2026"), before those
// holding them otherwise ("23/11", "청구항 11 에서 청구항 23") and, last, those
// holding one of them, a title holding the run before a title holding its
// words apart (seen 2026-11-24 in a test workspace on synthetic pages, for
// "11/23", "11-23", "11.23", "2026-11-23" and "257-97"). After the titles
// equal to or starting with the keywords, the titles holding every run, then
// any page holding them, come before the other titles and bodies. A
// number's words are whole (searchNumberWord), so for "11/23" no "110/230",
// "1123" or "114-67 2383" is found, as Notion lists none. Notion orders the
// rest by a weight it learns; Leafen keeps the index's order. A word of
// letters and digits typed alone is its parts written joined ("13차" is 13
// and 차: workspaceSearchKeywordWords), which a word of a title or a body
// holds as its parts too ("13차 회의", "제13차"), the index holding a word's
// parts in order among its grams (searchLineGrams). Words typed with spaces
// between are such a run too, Notion listing for "13 차" what it lists for
// "13차" (seen 2026-11-30): for "Z 드라이브" its search lists the page
// holding "Z 드라이브" above those holding Z and 드라이브 apart, a scan's
// scattered Z or 드라이브 in another sense, and for "A 서버" the page holding
// "A 서버" above the other bodies holding both (seen 2026-12-07 on synthetic
// pages, in the search window and through its agent's search tool). A word
// with something written onto it ("Z 드라이브에") is another word there, as
// the index holds it, and Notion doesn't lift it either. Side by side is in
// one line of a page, a block or a sub-page's title, as Notion's search holds
// a phrase (workspace_search_line_phrases.go): the last word of a paragraph
// and the first of the next are apart.

// workspaceSearchJoinedRuns is the run of words a part of the keywords writes
// side by side, when it is of two words or more: the words joined by marks
// ("v7.2" is v7 and 2) or typed with spaces between ("z 드라이브"), a word of
// letters and digits alone its parts.
func workspaceSearchJoinedRuns(text string) [][]string {
	run := []string{}
	for _, field := range strings.Fields(text) {
		words := workspaceSearchWords(field)
		if len(words) == 1 {
			words, _ = workspaceSearchKeywordWords(words)
		}
		run = append(run, words...)
	}
	if len(run) < 2 {
		return nil
	}
	return [][]string{run}
}

// joinedPhrases are the joined runs, each a phrase of whole words in order.
func (keywords workspaceSearchKeywords) joinedPhrases() []string {
	phrases := make([]string, 0, len(keywords.Joined))
	for index, run := range keywords.Joined {
		phrase := `"` + strings.Join(run, " ") + `"`
		// A run written as a database item's ID is held as the ID's own word
		// too (database_unique_id_search.go).
		if id := keywords.joinedUniqueID(index); id != "" {
			phrase = "(" + phrase + " OR " + id + ")"
		}
		phrases = append(phrases, phrase)
	}
	return phrases
}

// workspaceSearchPlainWords are the words of a search's plain keywords
// (workspaceSearchPlainText) a page's lines are looked through for, as the
// keywords read them: "11/23" is 11 and 23, which a line holds as "11-23" or
// "청구항 11 … 23" too, as Notion's result lines show (seen 2026-11-24), and
// "13차" 13 and 차.
func workspaceSearchPlainWords(plainQuery string) []string {
	words, _ := workspaceSearchKeywordWords(workspaceSearchWords(plainQuery))
	return words
}

// workspaceSearchJoinedPages bounds the pages one search reads holding a
// joined run; past them, a page holding one stands with the others.
const workspaceSearchJoinedPages = 2000

type workspaceSearchJoinedRead struct {
	read bool
	// titles are the pages holding every joined run as written in titles the
	// title tiers find, and bodies those, holding the runs in a title or a
	// body, whose titles don't hold every keyword.
	titles, bodies map[string]bool
	// rows are the pages in the index's order.
	rows []workspaceSearchTierRow
}

// joinedPages reads once the pages holding every joined run as written: in
// a title, or in a line of a body (workspace_search_line_phrases.go) — of a
// chunk (whose words stand in order, with the end of the chunk before:
// workspace_search_chunks.go), or of a page's row indexed before chunks; a
// chunked page's row holds its body's words without their order. Every run
// is whole words, so the index reads no word's start, which a common one
// makes long (2026-10-19).
func (tiers workspaceSearchTiers) joinedPages() (*workspaceSearchJoinedRead, error) {
	joined := tiers.joined
	if joined.read {
		return joined, nil
	}
	joined.read, joined.titles, joined.bodies = true, map[string]bool{}, map[string]bool{}
	runs := tiers.match.Keywords.Joined
	var held map[string]bool
	for index, phrase := range tiers.match.Joined {
		found := map[string]bool{}
		rows := []struct {
			PageID  string `db:"page_id"`
			Row     int64  `db:"row"`
			Chunked bool   `db:"chunked"`
			Title   string `db:"title"`
		}{}
		if err := tiers.app.DB().NewQuery(`
			SELECT [[projection]].[[page_id]], [[fts]].[[rowid]] AS [[row]], [[projection]].[[chunked]], [[projection]].[[title_folded]] AS [[title]]
			FROM {{leafen_search_pages_fts}} [[fts]]
			CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
				ON [[projection]].[[fts_row]] = [[fts]].[[rowid]]
			WHERE {{leafen_search_pages_fts}} MATCH {:match} LIMIT {:bound}
		`).Bind(dbx.Params{
			"match": workspaceSearchScopedMatch(tiers.workspaceID, "{title body grams} : "+phrase), "bound": workspaceSearchJoinedPages,
		}).All(&rows); err != nil {
			return nil, err
		}
		// A body's lines are read for the run: a page's row indexed before
		// chunks, and the chunks holding it, up to the bound's pages.
		lines := []workspaceSearchFoundRow{}
		for _, row := range rows {
			switch {
			case readWorkspaceSearchText(row.Title, true).holdsRun(runs[index]):
				found[row.PageID] = true
			case !row.Chunked:
				lines = append(lines, workspaceSearchFoundRow{PageID: row.PageID, Row: row.Row})
			}
		}
		chunkScope := workspaceSearchFTSTerm("workspace_token", workspaceSearchChunkScopeToken(tiers.workspaceID))
		lines, err := tiers.joinedChunks(chunkScope+" AND {body grams} : "+phrase, lines)
		if err != nil {
			return nil, err
		}
		inLine, err := workspaceSearchRowsHoldInALine(tiers.app, lines, tiers.match.Keywords.joinedLinePhrases(index), true)
		if err != nil {
			return nil, err
		}
		for id := range inLine {
			found[id] = true
		}
		if held == nil {
			held = found
			continue
		}
		for id := range held {
			if !found[id] {
				delete(held, id)
			}
		}
	}
	if len(held) == 0 {
		return joined, nil
	}
	ids := make([]string, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	if err := tiers.app.DB().NewQuery(`
		SELECT [[fts_row]] AS [[row]], [[page_id]], [[title_folded]] AS [[title]] FROM {{leafen_search_pages}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace_id]] = {:workspaceId}
		ORDER BY [[fts_row]]
	`).Bind(dbx.Params{"ids": string(encoded), "workspaceId": tiers.workspaceID}).All(&joined.rows); err != nil {
		return nil, err
	}
	// A title holding every keyword is the title tiers' (the keywords' one
	// rule: workspace_search_keywords.go), one starting with them the
	// Starts tier's.
	for _, row := range joined.rows {
		title := readWorkspaceSearchText(row.Title, true)
		holds := true
		for _, run := range runs {
			holds = holds && title.holdsRun(run)
		}
		all, _ := tiers.match.Keywords.match(row.Title)
		switch {
		case !all:
			joined.bodies[row.PageID] = true
		case holds && !tiers.titleStarts(row.Title):
			joined.titles[row.PageID] = true
		}
	}
	return joined, nil
}

// joinedChunks adds to rows the chunks a match finds, until they are of the
// bound's pages: a page's other chunks found after that are left, as a page
// past the bound is.
func (tiers workspaceSearchTiers) joinedChunks(match string, rows []workspaceSearchFoundRow) ([]workspaceSearchFoundRow, error) {
	found, err := tiers.app.DB().NewQuery(`
		SELECT [[chunk]].[[page_id]], [[fts]].[[rowid]] AS [[row]] FROM {{leafen_search_pages_fts}} [[fts]]
		CROSS JOIN {{leafen_search_chunks}} [[chunk]] ON [[chunk]].[[fts_row]] = [[fts]].[[rowid]]
		WHERE {{leafen_search_pages_fts}} MATCH {:match}
	`).Bind(dbx.Params{"match": match}).Rows()
	if err != nil {
		return nil, err
	}
	defer found.Close()
	pages := map[string]bool{}
	for found.Next() {
		row := workspaceSearchFoundRow{}
		if err := found.ScanStruct(&row); err != nil {
			return nil, err
		}
		if !pages[row.PageID] && len(pages) == workspaceSearchJoinedPages {
			break
		}
		pages[row.PageID] = true
		rows = append(rows, row)
	}
	return rows, found.Err()
}

// joinedLinePhrases are the words a line holds a joined run by: the run's,
// and the database item's ID it writes (database_unique_id_search.go).
func (keywords workspaceSearchKeywords) joinedLinePhrases(index int) [][]string {
	phrases := [][]string{keywords.Joined[index]}
	if id := keywords.joinedUniqueID(index); id != "" {
		phrases = append(phrases, []string{strings.Trim(id, `"`)})
	}
	return phrases
}

// readJoined reads up to n of a joined tier's pages after a position, in
// the index's order: the titles holding the runs, or the body tier's pages
// holding them.
func (tiers workspaceSearchTiers) readJoined(tier int64, from workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, error) {
	if len(tiers.match.Joined) == 0 {
		return nil, nil
	}
	joined, err := tiers.joinedPages()
	if err != nil {
		return nil, err
	}
	of := joined.bodies
	if tier == workspaceSearchTierTitleJoined {
		of = joined.titles
	}
	at := sort.Search(len(joined.rows), func(index int) bool { return joined.rows[index].Row > from.Row })
	for at < len(joined.rows) {
		batch := []workspaceSearchTierRow{}
		for ; at < len(joined.rows) && len(batch) < n; at++ {
			if row := joined.rows[at]; of[row.PageID] {
				batch = append(batch, row)
			}
		}
		var held map[string]bool
		if tier == workspaceSearchTierBodyJoined {
			if held, err = tiers.bodyHolds(batch); err != nil {
				return nil, err
			}
		}
		matches := []workspaceSearchCandidate{}
		for _, row := range batch {
			if held == nil || held[row.PageID] {
				matches = append(matches, workspaceSearchCandidate{PageID: row.PageID, Score: tier, Row: row.Row})
			}
		}
		if len(matches) > 0 {
			return matches, nil
		}
	}
	return nil, nil
}

// bodyHolds is which of the pages holding the joined runs, their titles not
// holding every keyword, the body tier finds: each, when the keywords are the
// runs alone, which such a page holds whole; else those whose row matches
// the body tier's keywords, or, their words apart, whose chunks do
// (workspace_search_apart.go).
func (tiers workspaceSearchTiers) bodyHolds(rows []workspaceSearchTierRow) (map[string]bool, error) {
	held := make(map[string]bool, len(rows))
	words := 0
	for _, run := range tiers.match.Keywords.Joined {
		words += len(run)
	}
	for _, row := range rows {
		held[row.PageID] = true
	}
	if len(tiers.match.Keywords.Phrases) == 0 && words == len(tiers.match.Keywords.Words) || len(held) == 0 {
		return held, nil
	}
	ids := make([]string, 0, len(held))
	for id := range held {
		ids = append(ids, id)
	}
	apart, err := tiers.apartPages()
	if err != nil {
		return nil, err
	}
	inBody := []string{}
	if err := tiers.app.DB().NewQuery(`
		SELECT [[projection]].[[page_id]] FROM {{leafen_search_pages_fts}} [[fts]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
			ON [[projection]].[[fts_row]] = [[fts]].[[rowid]]
		WHERE {{leafen_search_pages_fts}} MATCH {:match}
	`).Bind(dbx.Params{
		"match": workspaceSearchScopedMatch(tiers.workspaceID, workspaceSearchPagesMatch(searchPageTerms(ids, workspaceSearchPageToken),
			"("+tiers.match.Loose+") NOT "+workspaceSearchTitleMatch(tiers.match.Exact))),
	}).Column(&inBody); err != nil {
		return nil, err
	}
	body := make(map[string]bool, len(inBody)+len(apart))
	for _, id := range inBody {
		body[id] = true
	}
	for _, page := range apart {
		body[page.PageID] = true
	}
	for id := range held {
		if !body[id] {
			delete(held, id)
		}
	}
	return held, nil
}
