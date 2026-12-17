package app

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The person's search window searches every workspace they reach unless its
// "this workspace" chip, which their account keeps, holds it to the one open
// (everywhere=true asks for all). It goes the way the agent's search goes
// (mcp_tool_search_scope.go): the workspaces the person reaches, each admitted
// as the window's search of it alone admits it — a member, or a guest who
// finds only what is shared with them (authorizeWorkspaceReader) — one they
// left out; their matches merged in the search's order, a match's tier or its
// time for a time sort, the open workspace's first among alike
// (workspaceSearchTakeAcross); each going on from its own place, which the
// next cursor keeps for all ("a." places, encodeMCPSearchPlaces).
//
// It searches them side by side within one request and answers once: the
// open workspace always, as its own search does (checking for
// workspaceSearchCheckBudget, then answering that it goes on), and the others
// for as long as everywhereSearchBudget, as many at once as
// everywhereSearchParallel. One not searched in that time, or still checking
// its matches, comes with the next page, under the rows shown (the window's
// "more" read), so no row shown or chosen moves. A key's call (an agent's,
// an app's) searches the workspace it names, as before: an agent chooses its
// workspaces itself (leafen_search). A teamspace, a page or a data source
// chosen keeps the search to the workspace it is in, the one named.

const (
	everywhereSearchBudget   = mcpSearchAcrossBudget
	everywhereSearchParallel = 4
)

// searchesEveryWorkspace is whether a search of the window asks every
// workspace its person reaches.
// It is one condition, not steps that return false: the operation list
// reads a step that returns false on a query value as a refusal without it
// (scripts/native-operation-inputs), and a search without everywhere is
// no refusal but the open workspace's.
func searchesEveryWorkspace(event *core.RequestEvent, filter workspaceSearchFilter) bool {
	_, keyed := userKeyOf(event)
	return event.Request.URL.Query().Get("everywhere") == "true" && !keyed &&
		len(filter.Teamspaces) == 0 && len(filter.In) == 0 && len(filter.DataSources) == 0
}

// personSearchWorkspaces are the workspaces a person's search window
// searches: the one open first, then the others of their workspace list —
// those they are in and those they are a guest in, not an app's own — each
// admitted as the window's search of it alone, those they used last first.
func personSearchWorkspaces(app core.App, userID string, open workspaceAuthorization) ([]workspaceAuthorization, error) {
	members, guests, err := loadSwitcherWorkspaces(app, userID)
	if err != nil {
		return nil, err
	}
	others := []workspaceAuthorization{}
	for _, row := range append(members, guests...) {
		if row.ID == open.WorkspaceID || row.AppInstallID != "" {
			continue
		}
		authorization, err := authorizeWorkspaceReader(app, userID, row.ID)
		if isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		others = append(others, authorization)
	}
	if others, err = mcpWorkspacesLastUsedFirst(app, userID, others); err != nil {
		return nil, err
	}
	return append([]workspaceAuthorization{open}, others...), nil
}

var errEverywhereSearchCursor = errors.New(errorCodeWorkspaceSearchCursorInvalid)

// everywhereSearch is one search of the window over several workspaces.
type everywhereSearch struct {
	app       core.App
	userID    string
	query     string
	queryHash string
	match     workspaceSearchMatch
	filter    workspaceSearchFilter
	limit     int
}

// advance searches a workspace from its place for a budget at most.
func (search everywhereSearch) advance(
	authorization workspaceAuthorization, place mcpSearchPlace, budget time.Duration,
) (workspaceSearchQueryStep, error) {
	bestMatch := search.filter.bestMatch()
	from := workspaceSearchCursor{PrincipalID: search.userID, WorkspaceID: authorization.WorkspaceID, QueryHash: search.queryHash}
	indexCursor, hasIndexCursor := workspaceSearchIndexCursor{}, false
	var err error
	switch raw := place.Cursor; {
	case raw == "":
	case strings.HasPrefix(raw, "i."):
		indexCursor, hasIndexCursor, err = decodeWorkspaceSearchIndexCursor(
			strings.TrimPrefix(raw, "i."), search.userID, authorization.WorkspaceID, search.queryHash, bestMatch)
	case strings.HasPrefix(raw, "r."):
		from, err = decodeWorkspaceSearchCursor(
			strings.TrimPrefix(raw, "r."), search.userID, authorization.WorkspaceID, search.queryHash, bestMatch)
	default:
		err = errEverywhereSearchCursor
	}
	if err != nil {
		return workspaceSearchQueryStep{}, errEverywhereSearchCursor
	}
	return findWorkspaceSearchWithin(budget, search.app, authorization, personReader(search.userID),
		search.query, search.match, from, indexCursor, hasIndexCursor, search.limit, search.filter)
}

// after is where a workspace's search goes on from after one of its matches.
func (search everywhereSearch) after(workspaceID string, step workspaceSearchQueryStep) func(workspaceSearchCandidate) (string, error) {
	return func(last workspaceSearchCandidate) (string, error) {
		next, err := encodeWorkspaceSearchCursor(workspaceSearchCursor{
			PrincipalID: search.userID, WorkspaceID: workspaceID, QueryHash: search.queryHash,
			Revision: step.Revision, Score: last.Score, PageID: last.PageID, Row: last.Row,
		})
		return "r." + next, err
	}
}

// everywhereSearchStep is a workspace's part of one call: its step, or none
// where it wasn't searched in time.
type everywhereSearchStep struct {
	step *workspaceSearchQueryStep
	err  error
}

// searchSideBySide searches the places not done side by side: the first of
// them (lead) checking as long as a search of it alone, the others until the
// call's budget is up, none starting after it.
func (search everywhereSearch) searchSideBySide(
	workspaces map[string]workspaceAuthorization, places []mcpSearchPlace, lead int,
) []everywhereSearchStep {
	deadline := time.Now().Add(everywhereSearchBudget)
	steps := make([]everywhereSearchStep, len(places))
	work := make(chan int, len(places))
	for index, place := range places {
		if !place.Done {
			work <- index
		}
	}
	close(work)
	var group sync.WaitGroup
	for range min(everywhereSearchParallel, len(places)) {
		group.Add(1)
		go func() {
			defer group.Done()
			for index := range work {
				budget := workspaceSearchCheckBudget
				if index != lead {
					if budget = time.Until(deadline); budget <= 0 {
						continue
					}
				}
				// A defect in one workspace's search is its error (panic_guard.go).
				var step workspaceSearchQueryStep
				err := guardedError(search.app, "workspace search", func() (err error) {
					step, err = search.advance(workspaces[places[index].WorkspaceID], places[index], budget)
					return err
				})
				steps[index] = everywhereSearchStep{step: &step, err: err}
			}
		}()
	}
	group.Wait()
	return steps
}

func searchEveryWorkspace(
	event *core.RequestEvent, userID, workspaceID, query string, limit int, filter workspaceSearchFilter,
) error {
	open, err := authorizeWorkspaceReader(event.App, userID, workspaceID)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if err != nil {
		return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "authorize", errorCodeWorkspaceSearchFailed, "Couldn't search.")
	}
	workspaces, err := personSearchWorkspaces(event.App, userID, open)
	if err != nil {
		return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "workspaces", errorCodeWorkspaceSearchFailed, "Couldn't search.")
	}
	queryFolded := foldSearchText(query)
	search := everywhereSearch{
		app: event.App, userID: userID, query: workspaceSearchPlainText(queryFolded),
		queryHash: workspaceSearchQueryHash(queryFolded + filter.hashKey()),
		match:     workspaceSearchMatchFor(queryFolded), filter: filter, limit: limit,
	}
	if search.match.Exact == "" && query != "" {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchInvalid,
			refusalMessage("Check the search query.", "q holds no words to look for"))
	}
	// A later page goes on from the places the last one gave, a call that
	// goes on checking from those it gave.
	raw := event.Request.URL.Query().Get("cursor")
	if raw == "" {
		raw = event.Request.URL.Query().Get("indexCursor")
	}
	places, err := mcpSearchPlaces(workspaces, raw)
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceSearchCursorInvalid, refusalMessage("Check the search query.", workspaceSearchCursorProblem))
	}
	byID := make(map[string]workspaceAuthorization, len(workspaces))
	for _, authorization := range workspaces {
		byID[authorization.WorkspaceID] = authorization
	}
	lead := -1
	for index, place := range places {
		if !place.Done {
			lead = index
			break
		}
	}
	steps := search.searchSideBySide(byID, places, lead)
	for _, part := range steps {
		if errors.Is(part.err, errWorkspaceSearchRevisionChanged) || errors.Is(part.err, errEverywhereSearchCursor) {
			return apiError(event, http.StatusConflict, errorCodeWorkspaceSearchCursorInvalid, "The search results changed. Search again from the start.")
		}
		if part.err != nil {
			return workspaceSearchInternalError(event, part.err, persistentReadWorkspaceSearch, "advance", errorCodeWorkspaceSearchFailed, "Couldn't search.")
		}
	}
	return search.answer(event, places, steps, lead)
}
