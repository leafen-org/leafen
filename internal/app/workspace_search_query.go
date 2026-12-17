package app

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A search checks its matches in order, a batch at a time, which the reader
// may see, until it has a page of results: ranked by title, it reads them in
// tiers as it goes (workspace_search_tiers.go); by a time sort, in their
// times' order (workspace_search_time_order.go). It used to look through
// every match in index order and check each before answering, so a common
// word in a big workspace took 47 calls and 9 s, and with people working, a
// minute and more (2026-10-15).
const (
	// workspaceSearchCheckBatch is the most matches checked at once; a
	// batch starts at what is still wanted and doubles while too few of it
	// are the reader's.
	workspaceSearchCheckBatch = 128
	// workspaceSearchCheckBudget is how long one call of the app's search
	// checks, besides what it spends reading the rows its words hold
	// (workspaceSearchRowSets.checking), before it answers that it goes on,
	// with where it was (the index cursor): matches a reader mostly can't
	// see are many. The app calls again at once; an agent's search checks
	// longer (mcpSearchCheckBudget).
	workspaceSearchCheckBudget = 400 * time.Millisecond
)

var errWorkspaceSearchRevisionChanged = errors.New(errorCodeWorkspaceSearchCursorInvalid)

type workspaceSearchCandidate struct {
	PageID string `db:"page_id"`
	Score  int64  `db:"score"`
	// Row is a title or body tier match's place in the index; a time sort's
	// match keeps there the tier it was found in, its score being its time.
	Row int64 `db:"row"`
}

// tier is the tier a match was found in (workspace_search_tiers.go), as
// tiered, or as a time sort keeps it; one a time sort found by its own words
// has its title's score (workspaceSearchTitleScore), which counts as the
// tiers do up to the body's.
func (candidate workspaceSearchCandidate) tier(tiered bool) int64 {
	if tiered {
		return candidate.Score
	}
	return candidate.Row
}

type workspaceSearchQueryStep struct {
	Rows        []storedWorkspaceSearchResult
	HasMore     bool
	Indexing    bool
	Revision    int
	IndexCursor workspaceSearchIndexCursor
	// Last is the last result's place, where a later page starts.
	Last workspaceSearchCandidate
	// Found are the matches its rows are read from, in their order, and read
	// reads some of them as rows: a search of several workspaces reads only
	// those its page takes (mcp_tool_search_workspaces.go).
	Found []workspaceSearchCandidate
	// Ahead is the match after Found that HasMore was told by.
	Ahead []workspaceSearchCandidate
	read  func(found []workspaceSearchCandidate) ([]storedWorkspaceSearchResult, error)
}

// advanceWorkspaceSearch is one call of the app's search, checking for
// workspaceSearchCheckBudget at most.
func advanceWorkspaceSearch(
	app core.App,
	authorization workspaceAuthorization,
	principalID string,
	queryFolded string,
	match workspaceSearchMatch,
	resultCursor workspaceSearchCursor,
	indexCursor workspaceSearchIndexCursor,
	hasIndexCursor bool,
	limit int,
	filter workspaceSearchFilter,
) (workspaceSearchQueryStep, error) {
	return advanceWorkspaceSearchWithin(workspaceSearchCheckBudget, app, authorization, principalID,
		queryFolded, match, resultCursor, indexCursor, hasIndexCursor, limit, filter)
}

// advanceWorkspaceSearchWithin checks matches for a budget at most before it
// answers that it goes on, and reads those it found as its rows.
func advanceWorkspaceSearchWithin(
	budget time.Duration,
	app core.App,
	authorization workspaceAuthorization,
	principalID string,
	queryFolded string,
	match workspaceSearchMatch,
	resultCursor workspaceSearchCursor,
	indexCursor workspaceSearchIndexCursor,
	hasIndexCursor bool,
	limit int,
	filter workspaceSearchFilter,
) (workspaceSearchQueryStep, error) {
	step, err := findWorkspaceSearchWithin(budget, app, authorization, personReader(principalID), queryFolded, match,
		resultCursor, indexCursor, hasIndexCursor, limit, filter)
	if err != nil || step.Indexing {
		return step, err
	}
	if step.Rows, err = step.read(step.Found); err != nil {
		return workspaceSearchQueryStep{}, err
	}
	return step, nil
}

// findWorkspaceSearchWithin is advanceWorkspaceSearchWithin leaving the
// matches it found unread: its step's read reads them. It finds them as its
// reader reads them, an agent's token held to chosen pages only those under
// them, so its page fills with what that reader is shown.
func findWorkspaceSearchWithin(
	budget time.Duration,
	app core.App,
	authorization workspaceAuthorization,
	reader wordsReader,
	queryFolded string,
	match workspaceSearchMatch,
	resultCursor workspaceSearchCursor,
	indexCursor workspaceSearchIndexCursor,
	hasIndexCursor bool,
	limit int,
	filter workspaceSearchFilter,
) (workspaceSearchQueryStep, error) {
	// The index as it stands (workspace_search_indexer.go). A few waiting
	// pages — what someone just wrote — are settled first when no one else
	// is settling; otherwise the indexer has them within a moment, and the
	// search doesn't wait.
	settleWorkspaceSearchBriefly(app, authorization.WorkspaceID)
	// The matches' permissions are decided once a call (access_memo.go).
	app = withAccessMemo(app)
	revision, err := workspaceSearchRevision(app, authorization.WorkspaceID)
	if err != nil {
		return workspaceSearchQueryStep{}, err
	}
	if !hasIndexCursor {
		indexCursor = newWorkspaceSearchIndexCursor(
			reader.principalID, authorization.WorkspaceID, resultCursor.QueryHash,
			revision, resultCursor.Score, resultCursor.PageID, resultCursor.Row, limit,
		)
	} else if indexCursor.Limit != limit {
		return workspaceSearchQueryStep{}, errWorkspaceSearchRevisionChanged
	}

	// A later page of results starts after the last result shown; a call
	// that goes on starts after the last match the one before it checked.
	tiered := filter.bestMatch()
	from := workspaceSearchCandidate{Score: indexCursor.AfterScore, PageID: indexCursor.AfterPageID, Row: indexCursor.AfterRow}
	if indexCursor.CheckedPageID != "" {
		from = workspaceSearchCandidate{Score: indexCursor.CheckedScore, PageID: indexCursor.CheckedPageID, Row: indexCursor.CheckedRow}
	}
	// A batch's filter keeps to titles by the title scores a time sort has
	// already given its own scores in place of.
	batchFilter := filter
	// The rows each of its terms holds are read once a call
	// (workspace_search_row_sets.go).
	sets := newWorkspaceSearchRowSets(app, authorization.WorkspaceID, match)
	// next is the next matches after a place, up to n, with the last place
	// looked at and whether more may follow.
	var next func(after workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, workspaceSearchCandidate, bool, error)
	// A filter that leaves out pages is asked of a ranked search's matches
	// before anything else (workspace_search_narrowed.go); a time sort has
	// kept to it already (workspace_search_time_narrow.go).
	narrowed := tiered && filter.narrowsPages()
	if tiered {
		tiers := newWorkspaceSearchTiers(app, authorization.WorkspaceID, queryFolded, match, filter.TitleOnly)
		tiers.rows = sets
		next = tiers.after
		if narrowed {
			next = newWorkspaceSearchNarrowed(tiers, reader, filter).after
		}
	} else {
		// A time sort reads its matches by their times
		// (workspace_search_time_order.go).
		batchFilter.TitleOnly = false
		byTime, err := workspaceSearchByTime(app, authorization, queryFolded, match, filter, sets)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		next = func(after workspaceSearchCandidate, n int) ([]workspaceSearchCandidate, workspaceSearchCandidate, bool, error) {
			batch, err := byTime(after, n)
			if err != nil || len(batch) == 0 {
				return nil, after, false, err
			}
			return batch, batch[len(batch)-1], true, nil
		}
	}
	// Matches certainly closed to the reader are left out first; a match
	// is the reader's as they read it (workspace_search_reader.go).
	closed, err := newWorkspaceSearchHiddenReader(app, authorization.WorkspaceID, reader.principalID)
	if err != nil {
		return workspaceSearchQueryStep{}, err
	}
	reading := newWorkspaceSearchReading(reader, authorization.WorkspaceID, match, queryFolded, tiered)
	// What an earlier call found comes back in its cursor, which anyone may
	// write: it is checked again before it is shown.
	found := workspaceSearchCursorCandidates(indexCursor)
	if len(found) > 0 {
		ids := make([]string, 0, len(found))
		for _, candidate := range found {
			ids = append(ids, candidate.PageID)
		}
		readable, err := reader.opens(app, ids)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		if found, err = liveWorkspaceSearchCandidates(app, authorization, found); err != nil {
			return workspaceSearchQueryStep{}, err
		}
		found = slices.DeleteFunc(found, func(candidate workspaceSearchCandidate) bool { return !readable[candidate.PageID] })
		if found, err = reading.keep(app, found, len(found)); err != nil {
			return workspaceSearchQueryStep{}, err
		}
	}
	// A page settled again while it is searched keeps its row, but one whose
	// place was taken stands at a later row (workspace_search_projection.go):
	// it is found once, where it was first (2026-10-22: a benchmark's
	// searches got cursors holding a page twice, which the next call refused).
	seen := make(map[string]bool, len(found))
	for _, candidate := range found {
		seen[candidate.PageID] = true
	}
	if narrowed {
		budget *= workspaceSearchNarrowedBudgets
	}
	checked, size := sets.checking(), 0
	for len(found) <= limit {
		size = min(max(size*2, limit+1-len(found), 16), workspaceSearchCheckBatch)
		batch, last, more, err := next(from, size)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		if !more {
			break
		}
		from = last
		// What a token held to chosen pages doesn't reach goes before anything else is read of it.
		if batch, err = reader.keepReached(app, batch); err != nil {
			return workspaceSearchQueryStep{}, err
		}
		kept, err := liveWorkspaceSearchCandidates(app, authorization, batch)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		// What is certainly closed goes first, before the index and the
		// filters are asked of it.
		ids := make([]string, 0, len(kept))
		for _, candidate := range kept {
			ids = append(ids, candidate.PageID)
		}
		hidden, err := closed.hidden(app, ids)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		kept = slices.DeleteFunc(kept, func(candidate workspaceSearchCandidate) bool { return hidden[candidate.PageID] })
		// Phrases and a word's pairs in order, where the page's row keeps none.
		if kept, err = workspaceSearchKeepOrderedForms(app, authorization.WorkspaceID, match.Ordered, match.OrderedForms, kept, tiered); err != nil {
			return workspaceSearchQueryStep{}, err
		}
		if !narrowed {
			if kept, err = applyWorkspaceSearchFilter(app, batchFilter, kept); err != nil {
				return workspaceSearchQueryStep{}, err
			}
		}
		ids = make([]string, 0, len(kept))
		for _, candidate := range kept {
			ids = append(ids, candidate.PageID)
		}
		readable, err := reader.opens(app, ids)
		if err != nil {
			return workspaceSearchQueryStep{}, err
		}
		kept = slices.DeleteFunc(kept, func(candidate workspaceSearchCandidate) bool {
			return !readable[candidate.PageID] || seen[candidate.PageID]
		})
		if kept, err = reading.keep(app, kept, limit+1-len(found)); err != nil {
			return workspaceSearchQueryStep{}, err
		}
		for _, candidate := range kept {
			if !seen[candidate.PageID] && len(found) <= limit {
				seen[candidate.PageID] = true
				found = append(found, candidate)
			}
		}
		if len(found) <= limit && checked() > max(budget, sets.spent) {
			indexCursor.CandidatePageIDs, indexCursor.CandidateScores, indexCursor.CandidateRows = []string{}, []int64{}, []int64{}
			for _, candidate := range found {
				indexCursor.CandidatePageIDs = append(indexCursor.CandidatePageIDs, candidate.PageID)
				indexCursor.CandidateScores = append(indexCursor.CandidateScores, candidate.Score)
				indexCursor.CandidateRows = append(indexCursor.CandidateRows, candidate.Row)
			}
			indexCursor.CheckedScore, indexCursor.CheckedPageID, indexCursor.CheckedRow = from.Score, from.PageID, from.Row
			return workspaceSearchQueryStep{
				Rows: []storedWorkspaceSearchResult{}, Indexing: true,
				Revision: revision, IndexCursor: indexCursor,
			}, nil
		}
	}

	hasMore := len(found) > limit
	step := workspaceSearchQueryStep{HasMore: hasMore, Revision: revision}
	if hasMore {
		found, step.Ahead = found[:limit], found[limit:]
	}
	step.Found = found
	if len(found) > 0 {
		step.Last = found[len(found)-1]
	}
	// A page gone or changed since it matched is left out.
	step.read = func(found []workspaceSearchCandidate) ([]storedWorkspaceSearchResult, error) {
		rows, err := hydrateWorkspaceSearchResults(app, authorization, queryFolded, match, found, tiered, sets)
		if err != nil {
			return nil, err
		}
		reading.show(app, rows)
		return rows, nil
	}
	return step, nil
}

// workspaceSearchInlineSettle is how many waiting pages a search settles
// itself: one person's last edits, not a busy workspace's backlog. Of them it
// makes only pages whose stored document is short, so a search never waits
// for a long page's whole document to be read; the indexer has those within a
// moment (2026-10-20: a search waited for pages of 750 KB others were typing).
const (
	workspaceSearchInlineSettle        = 8
	workspaceSearchInlineDocumentBytes = 64 << 10
)

// settleWorkspaceSearchBriefly settles a workspace's few waiting pages when
// no one else is settling them; it never waits for the stripe.
func settleWorkspaceSearchBriefly(app core.App, workspaceID string) {
	stripe := workspaceSearchStripe(workspaceID)
	if !stripe.TryLock() {
		return
	}
	defer stripe.Unlock()
	var waiting int
	// dropped read: only waits for search to settle; unread, it searches as it stands
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_search_dirty}} WHERE [[workspace_id]] = {:workspaceId} LIMIT {:limit})
	`).Bind(dbx.Params{"workspaceId": workspaceID, "limit": workspaceSearchInlineSettle + 1}).Row(&waiting); err != nil ||
		waiting == 0 || waiting > workspaceSearchInlineSettle {
		return
	}
	if _, _, err := drainWorkspaceSearchProjection(app, workspaceID, false, workspaceSearchInlineDocumentBytes); err != nil {
		app.Logger().Warn("search: settling waiting pages failed", "workspaceId", workspaceID, "error", err)
	}
}

func filterWorkspaceSearchCandidates(
	app core.App,
	principalID string,
	candidates []workspaceSearchCandidate,
) ([]workspaceSearchCandidate, error) {
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.PageID)
	}
	readable, err := readablePageIDs(app, principalID, ids)
	if err != nil {
		return nil, err
	}
	visible := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if readable[candidate.PageID] {
			visible = append(visible, candidate)
		}
	}
	return visible, nil
}

func newWorkspaceSearchIndexCursor(
	principalID string,
	workspaceID string,
	queryHash string,
	revision int,
	afterScore int64,
	afterPageID string,
	afterRow int64,
	limit int,
) workspaceSearchIndexCursor {
	return workspaceSearchIndexCursor{
		PrincipalID: principalID, WorkspaceID: workspaceID, QueryHash: queryHash,
		Revision: revision, CandidatePageIDs: []string{}, CandidateScores: []int64{}, CandidateRows: []int64{},
		Limit: limit, AfterScore: afterScore, AfterPageID: afterPageID, AfterRow: afterRow,
	}
}

// liveWorkspaceSearchCandidates keeps, of a batch of matches, the pages of
// the workspace out of trash, the database items whose rows and databases
// are out of trash, and the databases and templates found beside them that stand
// (workspace_search_databases.go); an item's page record is not a workspace
// page and does not carry its trash.
func liveWorkspaceSearchCandidates(
	app core.App,
	authorization workspaceAuthorization,
	candidates []workspaceSearchCandidate,
) ([]workspaceSearchCandidate, error) {
	if len(candidates) == 0 {
		return candidates, nil
	}
	ids := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		ids = append(ids, candidate.PageID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	live := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[projection]].[[page_id]] FROM {{leafen_search_pages}} [[projection]]
		WHERE [[projection]].[[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[projection]].[[workspace_id]] = {:workspaceId}
			AND [[projection]].[[owner_id]] = {:ownerId}
			AND (EXISTS (
				SELECT 1 FROM {{leafen_pages}} [[page]]
				WHERE [[page]].[[id]] = [[projection]].[[page_id]] AND [[page]].[[owner]] = {:ownerId}
					AND [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[in_trash]] = 0
					AND [[page]].[[data_source_id]] = ''
			) OR EXISTS (
				SELECT 1 FROM {{leafen_database_row_pages}} [[row_page]]
				WHERE [[row_page]].[[row_id]] = [[projection]].[[page_id]]
					AND [[row_page]].[[owner]] = {:ownerId} AND [[row_page]].[[workspace_id]] = {:workspaceId}
					AND ` + databaseRowNotTrashedSQL("[[row_page]].[[row_id]]") + `
					AND ` + databaseSourceNotTrashedSQL("[[row_page]].[[data_source_id]]") + `
					AND ` + searchSourceNotDeletedSQL("{:workspaceId}", "[[row_page]].[[data_source_id]]") + `
			) OR ` + searchDatabaseEntryLiveSQL("[[projection]]") + `)
	`).Bind(dbx.Params{
		"ids": string(encoded), "workspaceId": authorization.WorkspaceID, "ownerId": authorization.OwnerID,
	}).Column(&live); err != nil {
		return nil, err
	}
	alive := make(map[string]bool, len(live))
	for _, id := range live {
		alive[id] = true
	}
	kept := make([]workspaceSearchCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if alive[candidate.PageID] {
			kept = append(kept, candidate)
		}
	}
	return kept, nil
}

func workspaceSearchCursorCandidates(cursor workspaceSearchIndexCursor) []workspaceSearchCandidate {
	result := make([]workspaceSearchCandidate, 0, len(cursor.CandidatePageIDs))
	for index, pageID := range cursor.CandidatePageIDs {
		result = append(result, workspaceSearchCandidate{
			PageID: pageID, Score: cursor.CandidateScores[index], Row: cursor.CandidateRows[index],
		})
	}
	return result
}

// workspaceSearchScopedMatch keeps a match to one workspace; without
// keywords it matches every page of the workspace.
func workspaceSearchScopedMatch(workspaceID, matchExpression string) string {
	scope := workspaceSearchFTSTerm("workspace_token", workspaceSearchScopeToken(workspaceID))
	if matchExpression == "" {
		return scope
	}
	return scope + " AND (" + matchExpression + ")"
}

// workspaceSearchPagesMatch narrows a match to chosen pages.
func workspaceSearchPagesMatch(pageTerms []string, matchExpression string) string {
	pages := "(" + strings.Join(pageTerms, " OR ") + ")"
	if matchExpression == "" {
		return pages
	}
	return pages + " AND (" + matchExpression + ")"
}
