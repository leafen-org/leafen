package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// everywhereShown is a match a page of an everywhere search shows: its result
// and who last edited its page.
type everywhereShown struct {
	result workspaceSearchResult
	editor string
}

// answer answers one call of a search over several workspaces
// (workspace_search_everywhere.go). While its lead — the open workspace on
// the first page — still checks its matches, the call goes on, as a search
// of it alone does (indexing), the others searched again from their places
// once it has them; one of the others still checking goes on from where it
// was on a later page. Otherwise a page of the matches of those searched in
// time, merged in the search's order, each read only as the page takes it,
// and the places after it.
func (search everywhereSearch) answer(event *core.RequestEvent, places []mcpSearchPlace, steps []everywhereSearchStep, lead int) error {
	app := event.App
	finished := make([]*workspaceSearchQueryStep, len(places))
	response := workspaceSearchResponse{Results: []workspaceSearchResult{}, Actors: []workspaceSearchActor{}}
	leadChecking := false
	for index, part := range steps {
		if part.step == nil {
			continue
		}
		places[index].Started = true
		if index == lead {
			response.Revision = part.step.Revision
		}
		if !part.step.Indexing {
			finished[index] = part.step
			continue
		}
		next, err := encodeWorkspaceSearchIndexCursor(part.step.IndexCursor)
		if err != nil {
			return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "encode-index-cursor", errorCodeWorkspaceSearchFailed, "Couldn't search.")
		}
		places[index].Cursor = "i." + next
		leadChecking = leadChecking || index == lead
	}
	if leadChecking {
		encoded, err := encodeMCPSearchPlaces(places)
		if err != nil {
			return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "encode-index-cursor", errorCodeWorkspaceSearchFailed, "Couldn't search.")
		}
		response.Indexing, response.IndexCursor = true, &encoded
		return event.JSON(http.StatusOK, response)
	}

	taken := workspaceSearchTakeAcross(finished, make([]int, len(places)), search.limit)
	matches := make([][]workspaceSearchCandidate, len(places))
	for _, at := range taken {
		matches[at.place] = append(matches[at.place], finished[at.place].Found[at.row])
	}
	shown := make([]map[string]everywhereShown, len(places))
	for index, step := range finished {
		if step == nil {
			continue
		}
		workspaceID := places[index].WorkspaceID
		response.Backlog = response.Backlog || workspaceSearchBacklog(app, workspaceID)
		if len(matches[index]) == 0 {
			continue
		}
		// A page gone or changed since it matched is left out.
		rows, err := step.read(matches[index])
		if err != nil {
			return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "read", errorCodeWorkspaceSearchFailed, "Couldn't search.")
		}
		answered, err := answerWorkspaceSearchRows(event.Request.Context(), app, search.userID, workspaceID, rows, search.match, search.query)
		if err != nil {
			return workspaceSearchAnswerError(event, err)
		}
		shown[index] = make(map[string]everywhereShown, len(rows))
		for at, row := range rows {
			shown[index][row.PageID] = everywhereShown{result: answered.results[at], editor: answered.editors[at]}
		}
		recordContentReads(app, workspaceID, contentReaderOf(app, search.userID), answered.reads)
	}
	editors := make([]string, 0, len(taken))
	for _, at := range taken {
		if item, ok := shown[at.place][finished[at.place].Found[at.row].PageID]; ok {
			response.Results = append(response.Results, item.result)
			editors = append(editors, item.editor)
		}
	}
	markWorkspaceSearchForms(search.query, response.Results)
	if err := finishWorkspaceSearchAnswer(app, search.userID, &response, editors); err != nil {
		return workspaceSearchAnswerError(event, err)
	}

	more := false
	for index, place := range places {
		if step := finished[index]; step != nil {
			after, err := workspaceSearchPlaceAfter(place, *step, mcpSearchTakenOf(taken, index), search.after(place.WorkspaceID, *step))
			if err != nil {
				return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "encode-result-cursor", errorCodeWorkspaceSearchFailed, "Couldn't search.")
			}
			after.Started = true
			places[index] = after
		}
		more = more || !places[index].Done
	}
	if more {
		encoded, err := encodeMCPSearchPlaces(places)
		if err != nil {
			return workspaceSearchInternalError(event, err, persistentReadWorkspaceSearch, "encode-result-cursor", errorCodeWorkspaceSearchFailed, "Couldn't search.")
		}
		response.HasMore, response.NextCursor = true, &encoded
	}
	return event.JSON(http.StatusOK, response)
}
