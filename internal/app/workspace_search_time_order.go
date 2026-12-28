package app

import (
	"encoding/json"
	"sort"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A time sort lists its matches by when they were last edited or created,
// newest or oldest first: the pages holding every keyword in their own words,
// and, beyond a title's, those a search ranked by title finds besides — by
// their path, and matching some — ("morvadel" newest first lists "W406 plain
// child" under "W406 Morvadel parent" and "W406 fd plain row" of "W406
// Morvadel fulldb"; "xelvora quintabe", the pages holding one of them).
//
// It walks the plain pages in their times' order, keeping those that match as
// it goes — those holding every keyword, and those of the tiers past them
// read from the index's rows (workspace_search_time_beyond.go) — and ranks
// whole only the rest of the matches a search shows — database items,
// databases and templates, pages with a time stored otherwise, the pages
// found by their path or by their words kept apart — taking from the two in
// turn. Ranking every match before showing the first few grew with the
// workspace: on a common word, past a second on a small server at twenty
// thousand pages (2026-12-12).

// workspaceSearchTimeWalkFrom is the most matches the walk reads from the
// matches themselves; with more, it reads the pages by the index of their
// times, which comes to the first few at once. Below it, the index of the
// times would be looked through far past the few matches it holds: a word
// on 1% of thirty thousand pages took twice as long so.
const workspaceSearchTimeWalkFrom = 2048

// workspaceSearchTimeWalkMost bounds how many pages one look of the walk reads.
const workspaceSearchTimeWalkMost = 4096

// workspaceSearchTimeLayout is how a page's times are stored, which orders
// them as the times they are.
const workspaceSearchTimeLayout = "2006-01-02 15:04:05.000Z"

// The times the layout writes in four digits of year, the first and last.
var (
	workspaceSearchTimeFirst = time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	workspaceSearchTimeLast  = time.Date(9999, time.December, 31, 23, 59, 59, 999_000_000, time.UTC).UnixMilli()
)

// workspaceSearchByTime reads a time sort's matches in order: the next n
// after a position.
func workspaceSearchByTime(
	app core.App,
	authorization workspaceAuthorization,
	reading *workspaceSearchReading,
	queryFolded string,
	match workspaceSearchMatch,
	filter workspaceSearchFilter,
	sets *workspaceSearchRowSets,
) (func(after workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, error), error) {
	walk := workspaceSearchTimeWalk{
		app: app, workspaceID: authorization.WorkspaceID,
		query: queryFolded, keywords: match.Keywords, titleOnly: filter.TitleOnly, column: "updated",
		index:  "idx_leafen_pages_search_edited",
		newest: filter.Sort == workspaceSearchSortEditedNewest || filter.Sort == workspaceSearchSortCreatedNewest,
		// A plain page is of no data source: keeping to some, none is walked.
		none: len(filter.DataSources) > 0,
	}
	// A filter bounding the time the walk goes by bounds the walk: the pages
	// it would read outside the bounds are left out by the filter.
	after, before := filter.EditedAfter, filter.EditedBefore
	if filter.Sort == workspaceSearchSortCreatedNewest || filter.Sort == workspaceSearchSortCreatedOldest {
		walk.column, walk.index = "created", "idx_leafen_pages_workspace_created"
		after, before = filter.CreatedAfter, filter.CreatedBefore
	}
	if after > 0 && after <= workspaceSearchTimeLast {
		walk.since = time.UnixMilli(after).UTC().Format(workspaceSearchTimeLayout)
	}
	if before > 0 && before <= workspaceSearchTimeLast {
		walk.until = time.UnixMilli(before).UTC().Format(workspaceSearchTimeLayout)
	}
	// So does one keeping to pages, teamspaces or people
	// (workspace_search_time_narrow.go).
	narrowing, err := newWorkspaceSearchTimeNarrowing(filter)
	if err != nil {
		return nil, err
	}
	walk.narrowing = narrowing
	// The index rows holding every keyword, as one list, from the rows each
	// keyword holds, which the rest of the search reads too
	// (workspace_search_row_sets.go).
	tiers := newWorkspaceSearchTiers(app, reading, queryFolded, match, filter.TitleOnly, sets)
	held, err := tiers.rows.rows(match.Every)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(append([]int64{}, held...))
	if err != nil {
		return nil, err
	}
	walk.rows, walk.set = string(encoded), held
	matches := len(held)
	everyRows := walk.rows
	// Past them, the tiers read from the index's rows are walked with them,
	// the rest ranked whole (workspace_search_time_beyond.go).
	beyond, whole, err := tiers.timeBeyond()
	if err != nil {
		return nil, err
	}
	// The pages whose words are apart, found by their chunks, less those
	// holding every keyword in their index rows, read already.
	apart, err := sets.apart(match.LooseTerms)
	if err != nil {
		return nil, err
	}
	every := make(map[int64]bool, len(held))
	if len(apart)+len(whole) > 0 || beyond.walks() {
		for _, row := range held {
			every[row] = true
		}
	}
	if beyond.walks() {
		beyond.every = every
		for _, page := range apart {
			if !every[page.Row] {
				beyond.listed[page.PageID] = true
			}
		}
		if walk.set, walk.rows, err = beyond.rowsWalked(); err != nil {
			return nil, err
		}
		matches = len(walk.set)
		walk.beyond = beyond
	}
	walk.many, walk.held = matches > workspaceSearchTimeWalkFrom, &workspaceSearchTimeHeld{}
	ranked, err := walk.others()
	if err != nil {
		return nil, err
	}
	// A small place is walked from its own pages (workspace_search_place_pages.go).
	if err := walk.keepToPlace(filter); err != nil {
		return nil, err
	}
	listed := make(map[string]bool, len(ranked))
	for _, candidate := range ranked {
		listed[candidate.PageID] = true
	}
	for _, page := range apart {
		if !every[page.Row] && !listed[page.PageID] {
			listed[page.PageID] = true
			ranked = append(ranked, workspaceSearchCandidate{
				PageID: page.PageID, Score: workspaceSearchTitleScore(page.Title, queryFolded, match.Keywords, filter.TitleOnly),
			})
		}
	}
	// Those ranked whole, less those holding every keyword in their index
	// rows and those a tier walked lists first.
	if whole, err = walk.notWords(whole, every, everyRows); err != nil {
		return nil, err
	}
	if whole, err = beyond.unwalked(whole); err != nil {
		return nil, err
	}
	for _, candidate := range whole {
		if !listed[candidate.PageID] {
			listed[candidate.PageID] = true
			ranked = append(ranked, candidate)
		}
	}
	for index := range ranked {
		ranked[index].Row = ranked[index].Score
	}
	if ranked, err = workspaceSearchSortScores(app, filter, ranked); err != nil {
		return nil, err
	}
	if ranked, err = narrowing.narrowed(app, filter, ranked); err != nil {
		return nil, err
	}
	sort.Slice(ranked, func(left, right int) bool { return workspaceSearchBefore(ranked[left], ranked[right], false) })
	read := &workspaceSearchTimeRead{walk: walk, reads: workspaceSearchTimeWalkFirst}
	return func(after workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, error) {
		walked, err := read.after(after, n)
		if err != nil {
			return nil, err
		}
		rest := ranked
		if after.PageID != "" {
			rest = ranked[sort.Search(len(ranked), func(index int) bool { return workspaceSearchBefore(after, ranked[index], false) }):]
		}
		found := make([]workspaceSearchCandidate, 0, n)
		for len(found) < n && (len(walked) > 0 || len(rest) > 0) {
			if len(rest) == 0 || len(walked) > 0 && workspaceSearchBefore(walked[0], rest[0], false) {
				found, walked = append(found, walked[0]), walked[1:]
				continue
			}
			// A ranked match after the last page the walk read may come
			// after pages it hasn't read yet.
			if read.more && workspaceSearchBefore(read.last, rest[0], false) {
				break
			}
			found, rest = append(found, rest[0]), rest[1:]
		}
		return found, nil
	}, nil
}

// workspaceSearchTimeRead is what one call of a search has read of the walk:
// the pages it kept after a position, up to the last it read. A search checks
// its matches a batch at a time, each after the one before: the walk reads on
// from where it stopped, more at each look, so a filter keeping few of many
// matches asks the index a few times, not once for each batch.
type workspaceSearchTimeRead struct {
	walk  workspaceSearchTimeWalk
	from  workspaceSearchCandidate
	kept  []workspaceSearchCandidate
	last  workspaceSearchCandidate
	more  bool
	began bool
	reads int
}

// workspaceSearchTimeWalkFirst is how many pages the walk's first look reads.
const workspaceSearchTimeWalkFirst = 64

// after is at least n pages the walk keeps after a position, or every one
// left: those it read already, then more.
func (read *workspaceSearchTimeRead) after(position workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, error) {
	// A position between where the read began and the last page it read
	// (anywhere after it, once it read every page) goes on with what it
	// read; the start, or any other, reads again from there.
	start := position.PageID == ""
	if start || !read.began || read.from.PageID != "" && workspaceSearchBefore(position, read.from, false) ||
		read.more && workspaceSearchBefore(read.last, position, false) {
		read.kept, read.last, read.more, read.began = nil, position, true, true
	}
	read.from = position
	for !start && len(read.kept) > 0 && !workspaceSearchBefore(position, read.kept[0], false) {
		read.kept = read.kept[1:]
	}
	for len(read.kept) < n && read.more {
		kept, last, more, err := read.walk.after(read.last, read.reads)
		if err != nil {
			return nil, err
		}
		read.kept, read.last, read.more = append(read.kept, kept...), last, more
		read.reads = min(read.reads*2, workspaceSearchTimeWalkMost)
	}
	return read.kept, nil
}

// workspaceSearchTimeWalk walks a workspace's plain pages in the order of a
// time, newest or oldest first, for the pages holding every keyword.
type workspaceSearchTimeWalk struct {
	app         core.App
	workspaceID string
	// rows is the index rows it reads, as a JSON list: those holding every
	// keyword, and those of the tiers it walks besides (beyond); set, the
	// same in order.
	rows      string
	set       []int64
	query     string
	keywords  workspaceSearchKeywords
	titleOnly bool
	// column is the time, updated or created, and index the index of the
	// workspace's pages by it.
	column string
	index  string
	newest bool
	// many is whether the matches are more than workspaceSearchTimeWalkFrom;
	// none, that the walk reads no page.
	many bool
	none bool
	// since and until bound the time the walk reads, from since on and
	// before until, stored as the layout writes them; "" for none.
	since string
	until string
	// beyond is the tiers past the pages holding every keyword it walks
	// besides, rows holding them; nil for none. held is what it read of few.
	beyond *workspaceSearchTimeBeyond
	held   *workspaceSearchTimeHeld
	// narrowing is the pages, teamspaces and people it keeps to.
	narrowing workspaceSearchTimeNarrowing
}

// walksSQL is whether page, a page record, is one the walk reads: a page of
// the workspace out of the trash, of no data source and none of its entries
// (entriesSQL), whose time is as the walk reads it (timedSQL). Its time is
// then the time its search facts give it (loadWorkspaceSearchCandidateFacts).
func (walk workspaceSearchTimeWalk) walksSQL(page string) string {
	return page + `.[[workspace]] = {:workspaceId} AND ` + page + `.[[in_trash]] = 0 AND ` + page + `.[[data_source_id]] = ''
		AND ` + walk.timedSQL(page) + ` AND NOT ` + workspaceSearchTimeEntriesSQL(page+`.[[id]]`)
}

// timedSQL is whether page's time is stored as the layout writes it — a
// time stored otherwise orders by its text apart from the time it is — and
// is not the zero time, which a search reads as none.
func (walk workspaceSearchTimeWalk) timedSQL(page string) string {
	at := page + `.[[` + walk.column + `]]`
	return `(strftime('%Y-%m-%d %H:%M:%fZ', ` + at + `) IS ` + at + ` AND ` + at + ` IS NOT '0001-01-01 00:00:00.000Z')`
}

// workspaceSearchTimeEntriesSQL is whether id is a database item, a database
// held in a page's body or a template of the workspace: a match a search
// shows by its own rule and time (liveWorkspaceSearchCandidates).
func workspaceSearchTimeEntriesSQL(id string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_database_row_pages}} [[entry_item]]
			WHERE [[entry_item]].[[row_id]] = ` + id + ` AND [[entry_item]].[[workspace_id]] = {:workspaceId})
		OR EXISTS (SELECT 1 FROM {{leafen_database_containers}} [[entry_database]]
			WHERE [[entry_database]].[[id]] = ` + id + ` AND [[entry_database]].[[kind]] = 'source' AND [[entry_database]].[[workspace_id]] = {:workspaceId})
		OR EXISTS (SELECT 1 FROM {{leafen_database_templates}} [[entry_template]]
			WHERE [[entry_template]].[[id]] = ` + id + ` AND [[entry_template]].[[workspace_id]] = {:workspaceId}))`
}

// workspaceSearchTimeWalkMatchesSQL is whether a search's index row, aliased
// projection, holds every keyword; the + keeps the index of the rows from
// being asked once for each of them.
const workspaceSearchTimeWalkMatchesSQL = `+[[projection]].[[fts_row]] IN (SELECT [[value]] FROM json_each({:rows}))`

// notWords leaves out, of the matches a search ranked by title finds beyond
// its words, the pages holding every keyword in their index rows (every, and
// rows as a JSON list), read already: by the row a match of the tiers read
// from the index carries, the others by asking the index.
func (walk workspaceSearchTimeWalk) notWords(
	candidates []workspaceSearchCandidate, every map[int64]bool, rows string,
) ([]workspaceSearchCandidate, error) {
	rowed := func(candidate workspaceSearchCandidate) bool {
		return workspaceSearchSomeTier(candidate.Score) || workspaceSearchFormTier(candidate.Score)
	}
	ids := []string{}
	for _, candidate := range candidates {
		if !rowed(candidate) {
			ids = append(ids, candidate.PageID)
		}
	}
	words := map[string]bool{}
	if len(ids) > 0 {
		encoded, err := json.Marshal(ids)
		if err != nil {
			return nil, err
		}
		held := []string{}
		if err := walk.app.DB().NewQuery(`
			SELECT [[projection]].[[page_id]] FROM {{leafen_search_pages}} [[projection]]
			WHERE [[projection]].[[page_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND ` + workspaceSearchTimeWalkMatchesSQL + `
		`).Bind(dbx.Params{"ids": string(encoded), "rows": rows}).Column(&held); err != nil {
			return nil, err
		}
		for _, id := range held {
			words[id] = true
		}
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !words[candidate.PageID] && !(rowed(candidate) && every[candidate.Row]) {
			kept = append(kept, candidate)
		}
	}
	return kept, nil
}

// after reads the next n plain pages after a position of the rows it reads,
// in order, and keeps those listed by them (workspaceSearchTimeBeyond.listedAs)
// that a search keeping to titles keeps. It reports the last page it read,
// where a later read goes on, and whether it read n, so that more may follow.
func (walk workspaceSearchTimeWalk) after(position workspaceSearchCandidate, n int) (
	kept []workspaceSearchCandidate, last workspaceSearchCandidate, more bool, err error,
) {
	if walk.none {
		return nil, position, false, nil
	}
	if !walk.many {
		return walk.held.after(walk, position, n)
	}
	rows, err := walk.read(position, n)
	if err != nil {
		return nil, position, false, err
	}
	kept, last = walk.keep(rows, position)
	return kept, last, len(rows) == n, nil
}

// read reads the next n plain pages after a position of the rows it reads, in order.
func (walk workspaceSearchTimeWalk) read(position workspaceSearchCandidate, n int) ([]workspaceSearchTimeRow, error) {
	params := dbx.Params{"workspaceId": walk.workspaceID, "rows": walk.rows, "limit": n}
	at := `[[page]].[[` + walk.column + `]]`
	from, order := "", "ASC"
	if walk.newest {
		order = "DESC"
	}
	if position.PageID != "" {
		// A position's score is its time, or the time less for newest first.
		moment := position.Score
		if walk.newest {
			moment = -moment
		}
		// A time the layout doesn't write is before or after every page.
		switch {
		case moment < workspaceSearchTimeFirst && walk.newest, moment > workspaceSearchTimeLast && !walk.newest:
			return nil, nil
		case moment < workspaceSearchTimeFirst, moment > workspaceSearchTimeLast:
		default:
			onward := ">"
			if walk.newest {
				onward = "<"
			}
			from = ` AND ` + at + ` ` + onward + `= {:at} AND (` + at + ` ` + onward + ` {:at} OR [[page]].[[id]] > {:afterId})`
			params["at"], params["afterId"] = time.UnixMilli(moment).UTC().Format(workspaceSearchTimeLayout), position.PageID
		}
	}
	if walk.since != "" {
		from += ` AND ` + at + ` >= {:since}`
		params["since"] = walk.since
	}
	if walk.until != "" {
		from += ` AND ` + at + ` < {:until}`
		params["until"] = walk.until
	}
	from += walk.narrowing.sql
	for name, value := range walk.narrowing.params {
		params[name] = value
	}
	// Few matches are read from the matches themselves, each page by its ID
	// (by the index of the pages' times, every page would be looked through
	// for each), many from the index of the pages' times: either way, the
	// same pages in the same order.
	pages := `{{leafen_pages}} [[page]] INDEXED BY [[` + walk.index + `]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] ON [[projection]].[[page_id]] = [[page]].[[id]]
		WHERE ` + walk.walksSQL("[[page]]") + from + ` AND ` + workspaceSearchTimeWalkMatchesSQL
	if !walk.many {
		pages = `json_each({:rows}) [[matched]]
		CROSS JOIN {{leafen_search_pages}} [[projection]] INDEXED BY [[idx_leafen_search_pages_fts_row]]
			ON [[projection]].[[fts_row]] = [[matched]].[[value]]
		CROSS JOIN {{leafen_pages}} [[page]] INDEXED BY [[idx_leafen_pages_workspace_id]] ON [[page]].[[id]] = [[projection]].[[page_id]]
		WHERE ` + walk.walksSQL("[[page]]") + from
	}
	rows := []workspaceSearchTimeRow{}
	err := walk.app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[projection]].[[title_folded]] AS [[title]], ` + at + ` AS [[at]], [[projection]].[[fts_row]] AS [[row]] FROM ` + pages + `
		ORDER BY ` + at + ` ` + order + `, [[page]].[[id]] LIMIT {:limit}
	`).Bind(params).All(&rows)
	return rows, err
}
