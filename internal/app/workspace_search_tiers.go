package app

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search ranked by title reads its matches in tiers, each a few at a
// time as they are checked, never all of them first: the pages titled with
// the keywords (by page), then those whose titles start with them (by
// title, then page; both from the folded titles' index), then the others
// whose titles match, then the rest (each in the index's order; the pages
// holding the keywords' joined runs as written, by their titles then by any
// words, come before the others: workspace_search_joined.go), then the
// pages whose path and words hold them (workspace_search_path.go), then,
// for several keywords, the pages that match only some of them: those whose
// titles hold some before those whose bodies alone do ("W406 Xelvora
// titleonly" and "W406 Quintabe titleonly" before "W406 plain bodytwo" for
// "xelvora quintabe"), and those holding some by their path alone last.
// Between them, a keyword of
// Korean held by its morphemes, not as written: the titles holding every
// keyword so, then any page (the form tiers, workspace_search_korean_tiers.go).
// On a common word in a big workspace, reading every match to rank it took
// most of a search (2026-10-15).
//
// The index's order is the order the pages came into it, older first: a
// page indexed again keeps its place (workspace_search_projection.go), so an
// edit, a rename, a new icon or sub-page doesn't move it within its tier,
// nor does who reads or when: a tier keeps a fixed order, the same for
// everyone at any time.
//
// A match's score is its tier; its row, in the body tier and among the
// pages matching some by their words, its place in the index, and among the
// pages found by their path, 0 for one whose title holds a keyword. A place
// among titles that start with the keywords is its page, whose title is
// read again to go on after it.

const (
	workspaceSearchTierExact = iota
	workspaceSearchTierStarts
	workspaceSearchTierTitleJoined
	workspaceSearchTierBodyJoined
	workspaceSearchTierTitle
	workspaceSearchTierBody
	workspaceSearchTierPath
	workspaceSearchTierFormTitle
	workspaceSearchTierFormBody
	workspaceSearchTierSomeTitle
	workspaceSearchTierSome
	workspaceSearchTierSomePath
)

// workspaceSearchTitleTier is whether a tier is of the pages whose titles
// hold every keyword.
func workspaceSearchTitleTier(score int64) bool {
	return score <= workspaceSearchTierTitleJoined || score == workspaceSearchTierTitle
}

// workspaceSearchTitleOnlyTier is whether a tier is one keeping to titles
// keeps: the pages whose titles hold every keyword, then those whose titles
// hold some, as "titles only" lists them in either sort ("longer zzzq"
// keeps the title "w nm longer", "37/19" the title "AB02b s192 대시보드"
// besides the titles holding both).
func workspaceSearchTitleOnlyTier(score int64) bool {
	return workspaceSearchTitleTier(score) || score == workspaceSearchTierFormTitle || score == workspaceSearchTierSomeTitle
}

// workspaceSearchSomeTier is whether a tier is of the pages matching some
// keywords by their own words.
func workspaceSearchSomeTier(score int64) bool {
	return score == workspaceSearchTierSomeTitle || score == workspaceSearchTierSome
}

// workspaceSearchResultTier names, for the search window, the tier a result
// was found in past the pages holding every keyword by their own words —
// found by its path, or holding some keywords by its title, by its body or
// by its path — and none among those: the window places a database's rows
// that its result doesn't stand for by it (searchDatabaseRows.ts), among
// the results of their tier ("qzxlorv qzxrask" lists the database's own
// row, holding "qzxlorv" alone, with the titles holding some before the
// bodies holding some, and its source "qzxbelm", found by the database's
// name alone, with the paths holding some, before "qzxw8 kid" under
// "qzxlorv note"). A time sort keeps the tier too (workspaceSearchCandidate.tier).
func workspaceSearchResultTier(found int64) string {
	switch found {
	case workspaceSearchTierPath:
		return workspaceSearchTierNamePath
	case workspaceSearchTierSomeTitle:
		return workspaceSearchTierNameSomeTitle
	case workspaceSearchTierSome:
		return workspaceSearchTierNameSome
	case workspaceSearchTierSomePath:
		return workspaceSearchTierNameSomePath
	}
	return ""
}

// workspaceSearchPathMatches bounds the pages one search reads whose titles
// hold a keyword, and the places it reads under them.
const workspaceSearchPathMatches = 2000

// workspaceSearchBefore orders matches: by tier, or by a time sort's score;
// then, in a title or body tier, by the index's order; then by page.
func workspaceSearchBefore(left, right workspaceSearchCandidate, tiered bool) bool {
	if left.Score != right.Score {
		return left.Score < right.Score
	}
	if tiered && left.Score >= workspaceSearchTierTitleJoined && left.Row != right.Row {
		return left.Row < right.Row
	}
	return left.PageID < right.PageID
}

// workspaceSearchInOrder is whether matches found one after another may
// stand in that order: a title tier's by its title, which a place doesn't
// keep, is not asked.
func workspaceSearchInOrder(left, right workspaceSearchCandidate, tiered bool) bool {
	if tiered && left.Score == workspaceSearchTierStarts && right.Score == workspaceSearchTierStarts {
		return left.PageID != right.PageID
	}
	return workspaceSearchBefore(left, right, tiered)
}

type workspaceSearchTiers struct {
	app         core.App
	workspaceID string
	// reading is the search's reader's, as whom a page's path is read
	// (workspace_search_path_reader.go).
	reading   *workspaceSearchReading
	query     string
	match     workspaceSearchMatch
	titleOnly bool
	// apart is the body tier's pages whose words are apart, read once, and
	// formApart the form body tier's.
	apart     *workspaceSearchApartRead
	formApart *workspaceSearchApartRead
	// path is what the search finds by pages' paths, read once.
	path *workspaceSearchPathRead
	// joined is the pages holding the keywords' joined runs, read once.
	joined *workspaceSearchJoinedRead
	// less is the pages holding every keyword by the index that hold only some
	// as the search's reader reads them (workspace_search_less_as_read.go).
	less *workspaceSearchLessRead
	// rows is the index rows each of its terms holds, read once for the call
	// it is read in (workspace_search_row_sets.go).
	rows *workspaceSearchRowSets
	// tierRead is what the call has read of each tier read from the index's
	// rows, and wholeRows whether it reads them whole from the start
	// (workspace_search_tier_rows.go).
	tierRead  map[int64]*workspaceSearchTierRead
	wholeRows bool
	// narrow keeps, of matches, those a filter that leaves out pages keeps
	// (workspace_search_narrowed.go); nil for none.
	narrow func(matches []workspaceSearchCandidate) ([]workspaceSearchCandidate, error)
}

type workspaceSearchApartRead struct {
	read  bool
	pages []workspaceSearchApartPage
}

// newWorkspaceSearchTiers is a search's tiers for its reader, whose reading
// asks them how pages found by their paths stand to them; sets is the rows of
// the call it is read in.
func newWorkspaceSearchTiers(
	app core.App, reading *workspaceSearchReading, queryFolded string, match workspaceSearchMatch, titleOnly bool, sets *workspaceSearchRowSets,
) workspaceSearchTiers {
	tiers := workspaceSearchTiers{
		app: app, workspaceID: reading.workspaceID, reading: reading, query: queryFolded, titleOnly: titleOnly,
		match: match, apart: &workspaceSearchApartRead{}, formApart: &workspaceSearchApartRead{}, path: &workspaceSearchPathRead{},
		joined: &workspaceSearchJoinedRead{}, less: &workspaceSearchLessRead{}, rows: sets,
		tierRead: map[int64]*workspaceSearchTierRead{},
	}
	// Keeping to titles, no path is read.
	if !titleOnly {
		reading.standings = tiers.pathStandings
	}
	return tiers
}

// after reads up to n matches after a position, in order, with the last
// place it looked at, where a later read goes on, and whether more may
// follow. Narrowed (narrow), it may find none of those it looked at, with
// more to follow.
func (tiers workspaceSearchTiers) after(position workspaceSearchCandidate, n int) (
	matches []workspaceSearchCandidate, last workspaceSearchCandidate, more bool, err error,
) {
	for tier := position.Score; tier <= tiers.last(); tier++ {
		if !tiers.reads(tier) {
			continue
		}
		from := position
		if tier != position.Score {
			from = workspaceSearchCandidate{Score: tier}
		}
		for {
			rows, err := tiers.list(tier, from, n)
			if err != nil {
				return nil, position, false, err
			}
			if len(rows) == 0 {
				break
			}
			from = rows[len(rows)-1].candidate(tier)
			matches, err := tiers.settle(tier, rows)
			if err != nil {
				return nil, position, false, err
			}
			if len(matches) > 0 || tiers.narrow != nil {
				return matches, from, true, nil
			}
		}
	}
	return nil, position, false, nil
}

// settle is which of the pages listed for a tier stand in it, as matches:
// those a narrowed search keeps, and of those, told last as it reads their
// lines, the ones holding the joined runs where the tier asks them.
func (tiers workspaceSearchTiers) settle(tier int64, rows []workspaceSearchTierRow) ([]workspaceSearchCandidate, error) {
	if tiers.narrow != nil {
		candidates := make([]workspaceSearchCandidate, 0, len(rows))
		for _, row := range rows {
			candidates = append(candidates, row.candidate(tier))
		}
		kept, err := tiers.narrow(candidates)
		if err != nil {
			return nil, err
		}
		stays := make(map[string]bool, len(kept))
		for _, candidate := range kept {
			stays[candidate.PageID] = true
		}
		rows = slices.DeleteFunc(rows, func(row workspaceSearchTierRow) bool { return !stays[row.PageID] })
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if tier == workspaceSearchTierBodyJoined {
		var err error
		if rows, err = tiers.settleJoined(rows); err != nil {
			return nil, err
		}
	}
	rowed := workspaceSearchRowsTier(tier)
	var complete map[string]bool
	if rowed {
		left, joined, err := tiers.completeOf(tier)
		if err != nil {
			return nil, err
		}
		if joined != nil && tier == workspaceSearchTierBody {
			pages := make([]string, 0, len(rows))
			for _, row := range rows {
				pages = append(pages, row.PageID)
			}
			if err := tiers.joinedHeld(joined, pages); err != nil {
				return nil, err
			}
		}
		complete = left
	}
	matches := make([]workspaceSearchCandidate, 0, len(rows))
	for _, row := range rows {
		if !rowed || tiers.keeps(row.PageID, row.Title, complete) {
			matches = append(matches, row.candidate(tier))
		}
	}
	return matches, nil
}

// workspaceSearchRowsTier is whether a tier is read from the index's rows by
// its match (rowsParts): the titles and the pages holding every keyword, as
// written or by their forms, and those matching some by their words.
func workspaceSearchRowsTier(tier int64) bool {
	return tier == workspaceSearchTierTitle || tier == workspaceSearchTierBody ||
		workspaceSearchFormTier(tier) || workspaceSearchSomeTier(tier)
}

// completeOf is, for a tier read from the index's rows, the pages it leaves
// to another: of the pages matching some keywords by their words, those whose
// own words hold some for the index alone, not for the search's reader, and
// those whose path holds the rest, found by their path — by time here, by
// tiers as each stands to the reader (byPath) — or, keeping to titles, which
// reads no path, by their titles; of the title and body tiers, those holding
// the joined runs, read before the others of their tier, returned besides for
// the body tier to tell as its window comes (workspace_search_joined_held.go).
func (tiers workspaceSearchTiers) completeOf(tier int64) (map[string]bool, *workspaceSearchJoinedRead, error) {
	if workspaceSearchSomeTier(tier) && !tiers.titleOnly {
		path, err := tiers.pathMatches()
		if err != nil {
			return nil, nil, err
		}
		if tiers.reading.tiered {
			return path.unread, nil, nil
		}
		left := maps.Clone(path.complete)
		maps.Copy(left, path.unread)
		return left, nil, nil
	}
	if (tier == workspaceSearchTierTitle || tier == workspaceSearchTierBody) && len(tiers.match.Joined) > 0 {
		joined, err := tiers.joinedPages()
		if err != nil {
			return nil, nil, err
		}
		if tier == workspaceSearchTierTitle {
			return joined.titles, joined, nil
		}
		return joined.held, joined, nil
	}
	return nil, nil, nil
}

// rowsParts is a tier read from the index's rows as the rows of a base less
// those of others. Titles that match the keywords as words, then everything
// else; a title starting with the keywords was read in its own tier. A title
// is kept whole in the index, with its pairs (workspaceSearchTitleMatch), so
// it is matched exactly; the rest is the page's words, whose ordered terms
// are checked after (workspace_search_order.go). Of the pages matching some,
// those whose titles hold some, then the rest; a title holds the last number
// typed as its start (SomeTitle) besides.
func (tiers workspaceSearchTiers) rowsParts(tier int64) (string, []string) {
	titled := workspaceSearchTitleMatch(tiers.match.Exact)
	switch tier {
	case workspaceSearchTierSomeTitle:
		// Keeping to titles, a title holding some keywords is one, whatever
		// its body holds.
		return tiers.match.SomeTitle, tiers.everyForms()
	case workspaceSearchTierSome:
		return tiers.match.Some, append(tiers.everyForms(), tiers.match.SomeTitle)
	case workspaceSearchTierFormTitle, workspaceSearchTierFormBody:
		return tiers.formParts(tier)
	case workspaceSearchTierTitle:
		return titled, nil
	}
	return tiers.match.Loose, []string{titled}
}

// apartOf is a tier's pages its match doesn't hold, which stand among the
// others of the tier by their rows: the body tier's and the form body tier's
// whose words are apart (workspace_search_apart.go), whose titles didn't
// match, and, in the tiers of the pages matching some, those holding every
// keyword but as their reader reads them (lessAsRead), which a time sort
// lists where they are.
func (tiers workspaceSearchTiers) apartOf(tier int64) ([]workspaceSearchApartPage, error) {
	if workspaceSearchSomeTier(tier) && tiers.reading.tiered && !tiers.titleOnly {
		return tiers.lessAsRead(tier)
	}
	if tier != workspaceSearchTierBody && tier != workspaceSearchTierFormBody {
		return nil, nil
	}
	apart, err := tiers.apartPages()
	if err != nil || tier == workspaceSearchTierBody {
		return apart, err
	}
	return tiers.formApartPages(apart)
}

// keeps is whether a page a tier's match found stands in the tier: not one
// whose title starts with the keywords, read in its own tier, nor one the
// tier leaves to another (completeOf).
func (tiers workspaceSearchTiers) keeps(pageID, title string, complete map[string]bool) bool {
	return !tiers.titleStarts(title) && !complete[pageID]
}

// list is up to n of the pages a tier may hold after a place, in its order
// (settle tells which stand in it).
func (tiers workspaceSearchTiers) list(tier int64, from workspaceSearchCandidate, n int) ([]workspaceSearchTierRow, error) {
	switch tier {
	case workspaceSearchTierExact:
		rows := []workspaceSearchTierRow{}
		err := tiers.app.DB().NewQuery(`
			SELECT [[page_id]], [[title_folded]] AS [[title]] FROM {{leafen_search_pages}} INDEXED BY [[idx_leafen_search_pages_workspace_title]]
			WHERE [[workspace_id]] = {:workspaceId} AND [[title_folded]] = {:query} AND [[page_id]] > {:after}
			ORDER BY [[page_id]] LIMIT {:limit}
		`).Bind(dbx.Params{
			"workspaceId": tiers.workspaceID, "query": tiers.query, "after": from.PageID, "limit": n,
		}).All(&rows)
		return rows, err
	case workspaceSearchTierStarts:
		// After a page, by its title as it stands; gone, from the start again.
		afterTitle, afterPage := tiers.query, ""
		if from.PageID != "" {
			var title string
			err := tiers.app.DB().NewQuery(`SELECT [[title_folded]] FROM {{leafen_search_pages}} WHERE [[page_id]] = {:pageId}`).
				Bind(dbx.Params{"pageId": from.PageID}).Row(&title)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				afterTitle, afterPage = title, from.PageID
			}
		}
		for {
			rows := []workspaceSearchTierRow{}
			if err := tiers.app.DB().NewQuery(`
				SELECT [[page_id]], [[title_folded]] AS [[title]] FROM {{leafen_search_pages}} INDEXED BY [[idx_leafen_search_pages_workspace_title]]
				WHERE [[workspace_id]] = {:workspaceId} AND [[title_folded]] > {:query} AND [[title_folded]] < {:queryEnd}
					AND [[title_folded]] >= {:afterTitle} AND ([[title_folded]], [[page_id]]) > ({:afterTitle}, {:afterPage})
				ORDER BY [[title_folded]], [[page_id]] LIMIT {:limit}
			`).Bind(dbx.Params{
				"workspaceId": tiers.workspaceID, "query": tiers.query, "queryEnd": tiers.query + "\U0010FFFF",
				"afterTitle": afterTitle, "afterPage": afterPage, "limit": n,
			}).All(&rows); err != nil {
				return nil, err
			}
			if len(rows) == 0 {
				return nil, nil
			}
			afterTitle, afterPage = rows[len(rows)-1].Title, rows[len(rows)-1].PageID
			if rows = slices.DeleteFunc(rows, func(row workspaceSearchTierRow) bool { return !tiers.titleStarts(row.Title) }); len(rows) > 0 {
				return rows, nil
			}
		}
	case workspaceSearchTierTitleJoined, workspaceSearchTierBodyJoined:
		return tiers.listJoined(tier, from.Row, n)
	case workspaceSearchTierPath, workspaceSearchTierSomePath:
		path, err := tiers.pathMatches()
		if err != nil {
			return nil, err
		}
		found := path.of(tier)
		// After a place, or from the start of the tier.
		at := 0
		if from.PageID != "" {
			at = sort.Search(len(found), func(index int) bool { return workspaceSearchBefore(from, found[index], true) })
		}
		rows := make([]workspaceSearchTierRow, 0, min(len(found)-at, n))
		for _, candidate := range found[at:min(len(found), at+n)] {
			rows = append(rows, workspaceSearchTierRow{Row: candidate.Row, PageID: candidate.PageID})
		}
		return rows, nil
	}
	return tiers.rowsAfter(tier, from.Row, n)
}

// apartPages reads once the body tier's pages whose words are apart.
func (tiers workspaceSearchTiers) apartPages() ([]workspaceSearchApartPage, error) {
	if !tiers.apart.read {
		apart, err := tiers.rows.apart(tiers.match.LooseTerms, workspaceSearchTitleMatch(tiers.match.Exact))
		if err != nil {
			return nil, err
		}
		tiers.apart.read, tiers.apart.pages = true, apart
	}
	return tiers.apart.pages, nil
}

// titleStarts is whether a title starts with the keywords and holds them as
// they are asked: a phrase's last word whole ("zorvek kravnid" doesn't
// start with "zorvek krav" in quotes). Such a page is read in its own tier.
func (tiers workspaceSearchTiers) titleStarts(title string) bool {
	if !strings.HasPrefix(title, tiers.query) {
		return false
	}
	all, _ := tiers.match.Keywords.match(title)
	return all
}

type workspaceSearchTierRow struct {
	Row    int64  `db:"row"`
	PageID string `db:"page_id"`
	Title  string `db:"title"`
}

// candidate is a page listed for a tier as its match: its place in a tier
// of titles is its page alone.
func (row workspaceSearchTierRow) candidate(tier int64) workspaceSearchCandidate {
	if tier == workspaceSearchTierExact || tier == workspaceSearchTierStarts {
		return workspaceSearchCandidate{PageID: row.PageID, Score: tier}
	}
	return workspaceSearchCandidate{PageID: row.PageID, Score: tier, Row: row.Row}
}
