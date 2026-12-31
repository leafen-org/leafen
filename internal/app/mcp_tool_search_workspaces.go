package app

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-search searches every workspace the connection was given, as
// Notion's searches its whole workspace, unless what it is given places it:
// a team or a workspace (teamspace_id), a page (page_url), a data source
// (data_source_url), or the workspace_id any tool takes (mcp_tool_arguments.go).
// It took no workspace_id and, on a connection reaching more than one, said
// it needed one (2026-11-13), so such a connection could not search at all.
//
// The workspaces' results come as one list in the search's order: a match's
// tier, or its time for a time sort (workspaceSearchBefore), a workspace's
// own matches in their order. Each workspace's search goes on from its own
// place, which next_cursor keeps for all of them.

const (
	mcpSearchAcrossPrefix    = "a."
	maxMCPSearchAcrossCursor = 64 << 10
)

// mcpSearchPlace is where one workspace's part of a search goes on from.
type mcpSearchPlace struct {
	WorkspaceID string `json:"w"`
	// Cursor is its own search's start_cursor; none starts at the first.
	Cursor string `json:"c,omitempty"`
	Done   bool   `json:"d,omitzero"`
	// Started says it has been searched: a call searches the workspaces it
	// has time for (mcpSearchAcrossBudget), the others once those are done.
	Started bool `json:"s,omitzero"`
}

// notionMCPSearchWorkspaces are the workspaces a notion-search searches.
func notionMCPSearchWorkspaces(app core.App, authority mcpAuthority, notion notionMCPSearchInput) ([]workspaceAuthorization, error) {
	one := func(input mcpWorkspaceInput) ([]workspaceAuthorization, error) {
		// Each result is judged as the person, as their screen's search does.
		input.PageChecked = true
		authorization, err := selectMCPWorkspace(app, authority, input, permissionWorkspaceRead)
		if err != nil {
			return nil, err
		}
		return []workspaceAuthorization{authorization}, nil
	}
	if id := strings.TrimSpace(notion.TeamspaceID); id != "" || len(authority.WorkspaceIDs) == 1 {
		return one(mcpWorkspaceInput{TeamspaceID: id, AllowImplicit: true})
	}
	if placed := notionMCPSearchPlaced(app, notion); placed != "" && slices.Contains(authority.WorkspaceIDs, placed) {
		return one(mcpWorkspaceInput{WorkspaceID: placed})
	}
	return mcpSearchEveryWorkspace(app, authority)
}

// notionMCPSearchPlaced is the workspace of the page or data source a
// search keeps to, "" for none found.
func notionMCPSearchPlaced(app core.App, notion notionMCPSearchInput) string {
	if raw := strings.TrimSpace(notion.PageURL); raw != "" {
		in, ok, err := mcpSearchPageKeptTo(app, raw)
		if err != nil || !ok {
			return ""
		}
		// dropped read: narrows a search's workspace only; unread, it searches where the person may read, each result still checked
		if record, err := app.FindRecordById(pagesCollection, in[0]); err == nil {
			return record.GetString("workspace")
		}
		// An inline database is kept to by its own ID.
		// dropped read: narrows a search's workspace only; unread, it searches where the person may read, each result still checked
		if location, err := loadMCPDatabaseContainerLocationWith(app, in[0], true); err == nil {
			return location.WorkspaceID
		}
		return ""
	}
	if raw := strings.TrimSpace(notion.DataSourceURL); raw != "" {
		dataSourceID, ok := mcpLocalDataSourceID(app, raw)
		if !ok {
			return ""
		}
		// dropped read: narrows a search's workspace only; unread, it searches where the person may read, each result still checked
		if location, err := loadMCPDataSourceLocationToRead(app, dataSourceID); err == nil {
			return location.WorkspaceID
		}
	}
	return ""
}

// searchMCPAcross searches workspaces as one, a page of results from where
// each one's search was: those not done, one after another in the order
// given, until the call has searched for mcpSearchAcrossBudget; the others
// once those are. lists is what of a result its answer lists (runMCPSearch).
func searchMCPAcross(
	app core.App, authority mcpAuthority, workspaces []workspaceAuthorization,
	filterOf func(workspaceID string) (workspaceSearchFilter, error), query, startCursor string, limit int,
	lists func(mcpSearchResult) bool,
) (mcpSearchOutput, error) {
	places, err := mcpSearchPlaces(workspaces, startCursor)
	if err != nil {
		return mcpSearchOutput{}, err
	}
	byID := map[string]workspaceAuthorization{}
	for _, authorization := range workspaces {
		byID[authorization.WorkspaceID] = authorization
	}
	began := time.Now()
	// One whose matches take long to check may check until the call's
	// checking time is up, as a search of that one workspace alone does;
	// none starts after it.
	deadline := began.Add(mcpSearchCheckBudget)
	runs := make([]*mcpSearchRun, len(places))
	checking, backlog, searchedOne := false, false, false
	for index, place := range places {
		if place.Done {
			continue
		}
		if searchedOne && time.Since(began) >= mcpSearchAcrossBudget {
			break
		}
		searchedOne = true
		authorization := byID[place.WorkspaceID]
		filter, err := filterOf(authorization.WorkspaceID)
		if err != nil {
			return mcpSearchOutput{}, err
		}
		budget := max(time.Until(deadline), workspaceSearchCheckBudget)
		run, err := advanceMCPSearch(app, authority, authorization, query, filter, place.Cursor, limit, budget)
		if err != nil {
			return mcpSearchOutput{}, err
		}
		places[index].Started = true
		if run.step.Indexing {
			// It goes on from where it was checking; the others are
			// searched again from their places once it has its matches.
			if places[index].Cursor, err = run.goesOn(); err != nil {
				return mcpSearchOutput{}, err
			}
			checking = true
			continue
		}
		runs[index] = &run
		backlog = backlog || workspaceSearchBacklog(app, authorization.WorkspaceID)
	}
	if checking {
		next, err := encodeMCPSearchPlaces(places)
		if err != nil {
			return mcpSearchOutput{}, err
		}
		searched, asked := mcpSearchPlacesStarted(places)
		return mcpSearchOutput{Results: []mcpSearchResult{}, HasMore: true, NextCursor: &next, Indexing: true, searched: searched, asked: asked}, nil
	}

	until := time.Now().Add(mcpSearchAheadBudget)
	taken, listed, err := mcpSearchTakeListed(app, authority, runs, limit, lists, until)
	if err != nil {
		return mcpSearchOutput{}, err
	}
	output := mcpSearchOutput{Results: []mcpSearchResult{}}
	if backlog {
		output.Backlog = mcpSearchBacklogNotice
	}
	reads := make([][]contentRead, len(places))
	for _, at := range taken {
		item, ok := listed[at.place][runs[at.place].step.Found[at.row].PageID]
		if !ok {
			continue
		}
		output.Results = append(output.Results, item.result)
		reads[at.place] = append(reads[at.place], item.reads...)
	}
	for index, found := range reads {
		if len(found) > 0 {
			recordMCPReads(app, authority, places[index].WorkspaceID, found)
		}
	}
	if err := markOutsideResults(app, authority, output.Results); err != nil {
		return mcpSearchOutput{}, err
	}
	for index, run := range runs {
		if run == nil {
			continue
		}
		if places[index], err = mcpSearchPlaceAfter(places[index], *run, taken, index); err != nil {
			return mcpSearchOutput{}, err
		}
		places[index].Started = true
	}
	output.searched, output.asked = mcpSearchPlacesStarted(places)
	more, err := mcpSearchMoreListed(app, authority, places, runs, taken, limit, lists, until)
	if err != nil {
		return mcpSearchOutput{}, err
	}
	if more {
		next, err := encodeMCPSearchPlaces(places)
		if err != nil {
			return mcpSearchOutput{}, err
		}
		output.HasMore, output.NextCursor = true, &next
	}
	return output, nil
}

type mcpSearchTaken struct{ place, row int }

// mcpSearchListed is a match a page took that its answer lists: its result
// and the reads of its passage.
type mcpSearchListed struct {
	result mcpSearchResult
	reads  []contentRead
}

// mcpSearchTakeListed takes a page of the workspaces' matches and reads them
// (mcpSearchTakenRows). A match the answer doesn't list — gone since it was
// found, an untitled empty page notion-search leaves out (lists) — leaves
// its place on the page to the next, a workspace whose matches run out while
// it has more searching on until until (mcpSearchOn), so a page holds as many
// results as when every match was read before they were merged.
func mcpSearchTakeListed(
	app core.App, authority mcpAuthority, runs []*mcpSearchRun, limit int, lists func(mcpSearchResult) bool, until time.Time,
) ([]mcpSearchTaken, []map[string]mcpSearchListed, error) {
	heads := make([]int, len(runs))
	taken := []mcpSearchTaken{}
	listed := make([]map[string]mcpSearchListed, len(runs))
	for shown := 0; shown < limit; {
		more := mcpSearchTake(runs, heads, limit-shown)
		if len(more) == 0 {
			searched, err := mcpSearchOn(app, runs, heads, limit, until)
			if err != nil {
				return nil, nil, err
			}
			if !searched {
				break
			}
			continue
		}
		if err := mcpSearchTakenRows(app, authority, runs, more, listed, lists); err != nil {
			return nil, nil, err
		}
		for _, at := range more {
			if _, ok := listed[at.place][runs[at.place].step.Found[at.row].PageID]; ok {
				shown++
			}
		}
		taken = append(taken, more...)
	}
	return taken, listed, nil
}

// mcpSearchTake merges the workspaces' matches in the search's order from
// where each was taken to (heads), up to want more (workspaceSearchTakeAcross).
func mcpSearchTake(runs []*mcpSearchRun, heads []int, want int) []mcpSearchTaken {
	steps := make([]*workspaceSearchQueryStep, len(runs))
	for index, run := range runs {
		if run != nil {
			steps[index] = &run.step
		}
	}
	return workspaceSearchTakeAcross(steps, heads, want)
}

// workspaceSearchTakeAcross merges workspaces' matches in the search's order
// from where each was taken to (heads), up to want more: by a match's tier,
// or its time for a time sort, matches alike coming from the workspace given
// first. A workspace whose matches run out while it has more ends the page
// where its later ones could come.
func workspaceSearchTakeAcross(steps []*workspaceSearchQueryStep, heads []int, want int) []mcpSearchTaken {
	taken := []mcpSearchTaken{}
	for len(taken) < want {
		best := -1
		for index, step := range steps {
			if step != nil && heads[index] < len(step.Found) &&
				(best < 0 || step.Found[heads[index]].Score < steps[best].Found[heads[best]].Score) {
				best = index
			}
		}
		if best < 0 {
			break
		}
		next := steps[best].Found[heads[best]].Score
		for index, step := range steps {
			if step != nil && heads[index] == len(step.Found) && step.HasMore && next > step.Last.Score {
				return taken
			}
		}
		taken = append(taken, mcpSearchTaken{place: best, row: heads[best]})
		heads[best]++
	}
	return taken
}

// mcpSearchOn searches on, until until, in each workspace whose matches a
// page took all of while it has more (extended): false when none did.
func mcpSearchOn(app core.App, runs []*mcpSearchRun, heads []int, limit int, until time.Time) (bool, error) {
	searched := false
	for index, run := range runs {
		if run == nil || heads[index] < len(run.step.Found) || !run.step.HasMore {
			continue
		}
		next, on, err := run.extended(app, limit, until)
		if err != nil {
			return false, err
		}
		if on {
			runs[index], searched = &next, true
		}
	}
	return searched, nil
}

// mcpSearchTakenRows reads, in each workspace, the matches a page took into
// listed, as the results an answer lists by page: only those, as reading a
// match — its passage, its title as its reader reads it — costs most of a
// workspace's search, and a page takes its results from a workspace or two.
// A match gone since it was found, or one an answer doesn't list, is none.
func mcpSearchTakenRows(
	app core.App, authority mcpAuthority, runs []*mcpSearchRun, taken []mcpSearchTaken,
	listed []map[string]mcpSearchListed, lists func(mcpSearchResult) bool,
) error {
	found := make([][]workspaceSearchCandidate, len(runs))
	for _, at := range taken {
		found[at.place] = append(found[at.place], runs[at.place].step.Found[at.row])
	}
	for index, matches := range found {
		if len(matches) == 0 {
			continue
		}
		rows, err := runs[index].read(matches)
		if err != nil {
			return err
		}
		rows = runs[index].shown(rows)
		results, reads, err := runs[index].results(app, authority, rows)
		if err != nil {
			return err
		}
		if listed[index] == nil {
			listed[index] = make(map[string]mcpSearchListed, len(rows))
		}
		for at, row := range rows {
			if lists != nil && !lists(results[at]) {
				continue
			}
			item := mcpSearchListed{result: results[at]}
			for _, read := range reads {
				if read.ID == row.PageID {
					item.reads = append(item.reads, read)
				}
			}
			listed[index][row.PageID] = item
		}
	}
	return nil
}

// mcpSearchMoreListed reports whether a search across workspaces has more
// after a page: a workspace not done that the call didn't search may; one
// it searched has while a match its answer lists is left after those the
// page took (listedAfter).
func mcpSearchMoreListed(
	app core.App, authority mcpAuthority, places []mcpSearchPlace, runs []*mcpSearchRun, taken []mcpSearchTaken,
	limit int, lists func(mcpSearchResult) bool, until time.Time,
) (bool, error) {
	for index, place := range places {
		if !place.Done && runs[index] == nil {
			return true, nil
		}
	}
	for index, place := range places {
		if place.Done {
			continue
		}
		more, err := runs[index].listedAfter(app, authority, lists, mcpSearchTakenOf(taken, index), limit, until)
		if err != nil || more {
			return more, err
		}
	}
	return false, nil
}

// mcpSearchTakenOf is how many of a workspace's matches a page took: its first.
func mcpSearchTakenOf(taken []mcpSearchTaken, index int) int {
	count := 0
	for _, at := range taken {
		if at.place == index {
			count++
		}
	}
	return count
}

// mcpSearchPlaceAfter is where a workspace's search goes on from after a
// page took some of its matches (workspaceSearchPlaceAfter).
func mcpSearchPlaceAfter(place mcpSearchPlace, run mcpSearchRun, taken []mcpSearchTaken, index int) (mcpSearchPlace, error) {
	return workspaceSearchPlaceAfter(place, run.step, mcpSearchTakenOf(taken, index), run.after)
}

// workspaceSearchPlaceAfter is where a workspace's search goes on from after
// a page took count of its matches: after the last taken; after all it found
// once all are taken (those an answer doesn't list too); where it was when
// none are.
func workspaceSearchPlaceAfter(
	place mcpSearchPlace, step workspaceSearchQueryStep, count int, after func(workspaceSearchCandidate) (string, error),
) (mcpSearchPlace, error) {
	switch {
	case count == len(step.Found) && (!step.HasMore || count == 0):
		return mcpSearchPlace{WorkspaceID: place.WorkspaceID, Done: true}, nil
	case count == 0:
		return place, nil
	}
	next, err := after(step.Found[count-1])
	return mcpSearchPlace{WorkspaceID: place.WorkspaceID, Cursor: next}, err
}

// mcpSearchPlaces reads a search's places from its start_cursor, or starts
// one in each workspace; a workspace the connection no longer searches is
// left out.
func mcpSearchPlaces(workspaces []workspaceAuthorization, startCursor string) ([]mcpSearchPlace, error) {
	if startCursor == "" {
		places := make([]mcpSearchPlace, 0, len(workspaces))
		for _, authorization := range workspaces {
			places = append(places, mcpSearchPlace{WorkspaceID: authorization.WorkspaceID})
		}
		return places, nil
	}
	invalid := mcpInvalid("start_cursor isn't one this search gave, or the search changed since: search again without it")
	raw, across := strings.CutPrefix(startCursor, mcpSearchAcrossPrefix)
	if !across || len(raw) > maxMCPSearchAcrossCursor {
		return nil, invalid
	}
	data, err := base64.RawURLEncoding.DecodeString(raw)
	places := []mcpSearchPlace{}
	if err != nil || json.Unmarshal(data, &places) != nil || len(places) == 0 {
		return nil, invalid
	}
	return slices.DeleteFunc(places, func(place mcpSearchPlace) bool {
		return !slices.ContainsFunc(workspaces, func(authorization workspaceAuthorization) bool {
			return authorization.WorkspaceID == place.WorkspaceID
		})
	}), nil
}

func encodeMCPSearchPlaces(places []mcpSearchPlace) (string, error) {
	data, err := json.Marshal(places)
	if err != nil {
		return "", failedBecause(errMCPToolFailed, err)
	}
	return mcpSearchAcrossPrefix + base64.RawURLEncoding.EncodeToString(data), nil
}

// mcpSearchPlacesStarted counts a search's workspaces searched so far, and all.
func mcpSearchPlacesStarted(places []mcpSearchPlace) (int, int) {
	started := 0
	for _, place := range places {
		if place.Started || place.Done {
			started++
		}
	}
	return started, len(places)
}
