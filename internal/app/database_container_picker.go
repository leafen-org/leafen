package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	databaseContainerPickerDefaultLimit = 12
	// A page may carry all one read goes through, so a window that counts the
	// hundred it holds or found reads them in one round trip.
	databaseContainerPickerMaximumLimit = databaseContainerPickerScanLimit
	databaseContainerPickerScanLimit    = 100
	databaseContainerPickerMaximumQuery = 128
	// The most sources a list asks to have first: those a block links ("추천").
	databaseContainerPickerMaximumFirst = 25
)

// databaseContainerPickerItem carries the view to copy into a new linked
// database, which owns its views instead of sharing the original's.
type databaseContainerPickerItem struct {
	ID     string `json:"id"`
	PageID string `json:"pageId"`
	// None of a page closed to the reader (SharedAlone).
	PageTitle string `json:"pageTitle"`
	// Shared with the reader on its own: the page that holds it is closed to
	// them, and says neither its name nor its kind here.
	SharedAlone  bool            `json:"sharedAlone,omitzero"`
	DataSourceID string          `json:"dataSourceId"`
	ViewID       string          `json:"viewId"`
	ViewType     string          `json:"viewType"`
	ViewName     string          `json:"viewName"`
	ViewConfig   json.RawMessage `json:"viewConfig"`
	Title        string          `json:"title"`
	// Every source's title in its database's order, while it holds more
	// than one: the database's name in the source's path.
	SourceTitles []databaseSourceTitle `json:"sourceTitles,omitempty"`
	// An inline database's own name while it holds several sources, none
	// while it has none (inline_database_own_name.go).
	DatabaseTitle     string          `json:"databaseTitle,omitempty"`
	PreviewProperties []graphProperty `json:"previewProperties,omitempty"`
	// The three properties its card's sketch shows
	// (databaseContainerPickerSketchProperties).
	SketchProperties []graphProperty `json:"sketchProperties,omitempty"`
	// Its page's kind, for the app to name it while it has no title as it
	// names a page everywhere (page_name_kind.go): a full-page database
	// "새 데이터베이스", a view block's "제목 없음".
	PageKind  string `json:"pageKind"`
	ViewBlock bool   `json:"viewBlock,omitzero"`
	// The source's own icon, none where it has none
	// (database_container_picker_icons.go).
	Icon     string `json:"icon,omitempty"`
	IconType string `json:"iconType,omitempty"`
}

type databaseContainerPickerResponse struct {
	Items      []databaseContainerPickerItem `json:"items"`
	NextCursor string                        `json:"nextCursor,omitempty"`
}

// databaseContainerPickerProblem is why a list of databases can't be read as
// asked.
func databaseContainerPickerProblem(workspaceID, query, adds, lead, match string, limit, first int) string {
	switch {
	case workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength:
		return queryPathProblem
	case utf8.RuneCountInString(query) > databaseContainerPickerMaximumQuery:
		return textFieldProblem("q", query, databaseContainerPickerMaximumQuery, false)
	case first > databaseContainerPickerMaximumFirst:
		return fmt.Sprintf("first lists %d databases, over %d", first, databaseContainerPickerMaximumFirst)
	case limit < 1 || limit > databaseContainerPickerMaximumLimit:
		return queryCountProblem("limit", databaseContainerPickerMaximumLimit, strconv.Itoa(limit))
	case adds != "" && adds != "rows":
		return queryChoiceProblem("adds", "rows", adds)
	case lead != "" && lead != "held":
		return queryChoiceProblem("lead", "held", lead)
	}
	return queryChoiceProblem("match", "name", match)
}

func readDatabaseContainerPicker(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := strings.TrimSpace(event.Request.URL.Query().Get("q"))
	after := strings.TrimSpace(event.Request.URL.Query().Get("cursor"))
	refused := func(problem string) error {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the database search scope.", problem))
	}
	limit := databaseContainerPickerDefaultLimit
	if rawLimit := strings.TrimSpace(event.Request.URL.Query().Get("limit")); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			return refused(queryCountProblem("limit", databaseContainerPickerMaximumLimit, rawLimit))
		}
		limit = parsed
	}
	// A cursor names the last source a page went through in this order.
	var cursor *databaseContainerPickerKey
	if after != "" {
		key, ok := readDatabaseContainerPickerCursor(after)
		if !ok {
			return refused(queryCursorProblem)
		}
		cursor = &key
	}
	first := []any{}
	for _, id := range strings.Split(event.Request.URL.Query().Get("first"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			if len(id) > maxGraphBlockIdentifierLength {
				return refused(identifierFieldProblem("one of first's IDs", id, maxGraphBlockIdentifierLength, true))
			}
			first = append(first, id)
		}
	}
	// "adds=rows" lists the databases a person may add rows to — a move's,
	// an action's that adds or edits pages, and the lists of sources to
	// build on — not those to link or relate to (database_added_rows.go).
	adds := strings.TrimSpace(event.Request.URL.Query().Get("adds"))
	// "lead=held": a list that, without a search, leads with the databases
	// held in the bodies of the pages the reader visited (databaseContainerPickerScope.held).
	lead := strings.TrimSpace(event.Request.URL.Query().Get("lead"))
	// "match=name": only those whose own name holds every word of the search
	// (databaseContainerPickerScope.byName).
	match := strings.TrimSpace(event.Request.URL.Query().Get("match"))
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength ||
		utf8.RuneCountInString(query) > databaseContainerPickerMaximumQuery ||
		len(first) > databaseContainerPickerMaximumFirst ||
		limit < 1 || limit > databaseContainerPickerMaximumLimit || (adds != "" && adds != "rows") || (lead != "" && lead != "held") ||
		(match != "" && match != "name") {
		return refused(databaseContainerPickerProblem(workspaceID, query, adds, lead, match, limit, len(first)))
	}
	// A guest is answered too, with the databases shared with them, as their
	// search is (database_container_picker_reader.go).
	workspace, err := authorizeWorkspaceReader(event.App, user.Id, workspaceID)
	if isPermissionDenied(err) {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	// A view block's unnamed source (a dashboard's, a waiting link's) is no
	// database to link, as a view block holds none:
	// every list of sources to link, search or relate to reads them here, in
	// one order (database_container_picker_order.go), one more than a page
	// goes through.
	scope := newDatabaseContainerPickerScope(event.App, workspace.OwnerID, workspaceID, user.Id, first, lead == "held")
	scope.byName = match == "name"
	// dropped read: words' language only; unread, an untitled source is searched by its English name
	if language, err := serverTextLanguage(event.App, user.Id, event.Request); err == nil {
		scope.untitled = databaseContainerPickerUntitledWordsIn(language)
	} else {
		scope.untitled = databaseContainerPickerUntitledWordsIn(accountLanguageEn)
	}
	keywords := readWorkspaceSearchKeywords(foldSearchText(query))
	rowless := map[string]bool{}
	if adds == "rows" {
		if rowless, err = workspaceSourcesTakingNoAddedRows(event.App, workspaceID); err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
		}
	}
	// Sources are read on, a window at a time (fillWindows' sizes), until
	// the page is full or none are left; a cursor follows only a full page
	// with more after it: a page that went through a hundred the reader
	// couldn't link and stopped there came back empty to a list that asks
	// once (the sidebar's "데이터베이스 보기" picker), with more to link
	// behind it (2026-11-23). Each decision on a page is asked once.
	reader, err := newDatabaseContainerPickerReader(event.App, user.Id)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	response := databaseContainerPickerResponse{Items: []databaseContainerPickerItem{}}
	for size := databaseContainerPickerScanLimit; ; size = min(size*2, windowFillLargest) {
		var candidates []databaseContainerPickerCandidate
		if query != "" {
			candidates, err = scope.search(query, cursor, size+1)
		} else {
			candidates, err = scope.list(cursor, size+1)
		}
		if err != nil {
			return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
		}
		processed := 0
		for index, candidate := range candidates {
			if index == size || len(response.Items) == limit {
				break
			}
			processed++
			item, shown := databaseContainerPickerShows(reader, workspace, workspaceID, candidate, keywords, rowless)
			if shown {
				response.Items = append(response.Items, item)
			}
		}
		if processed == 0 || processed == len(candidates) {
			break
		}
		if len(response.Items) == limit {
			response.NextCursor = candidates[processed-1].key.cursor()
			break
		}
		cursor = &candidates[processed-1].key
	}
	if err := fillDatabaseContainerPickerPageKinds(event.App, readerCloser(event.App, user.Id), response.Items); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	if err := fillDatabaseContainerPickerIcons(event.App, response.Items); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	if err := fillDatabaseContainerPickerSourceTitles(event.App, readerCloser(event.App, user.Id), &response); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	// The view it opens with, as its reader reads its settings.
	sight := newSettingsSight(event.App, user.Id)
	for index := range response.Items {
		if err == nil {
			item := &response.Items[index]
			item.ViewConfig, _, err = sight.rawViewConfig(item.DataSourceID, item.ViewConfig)
		}
	}
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database.", err)
	}
	names := newListedNames()
	for index := range response.Items {
		names.source(response.Items[index].DataSourceID, &response.Items[index].Title)
		names.page(response.Items[index].PageID, &response.Items[index].PageTitle)
	}
	names.asRead(event.App, user.Id)
	if err := fillDatabaseContainerPickerPreviews(event.App, user.Id, readerCloser(event.App, user.Id), &response); err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't load the database preview.", err)
	}
	return event.JSON(http.StatusOK, response)
}

// databaseContainerPickerShows is the item a found source is in the list,
// or false where it isn't: one taking no added rows a list of those asks,
// one the reader may open neither by its page nor by its own shares, or in
// another workspace, one in a
// page in the trash or under one — gone there with it, no list to link,
// move to or relate to offers it — and one found by its place by what of
// that place the reader can't read.
func databaseContainerPickerShows(
	reader databaseContainerPickerReader, workspace workspaceAuthorization, workspaceID string,
	candidate databaseContainerPickerCandidate, keywords workspaceSearchKeywords, rowless map[string]bool,
) (databaseContainerPickerItem, bool) {
	if rowless[candidate.DataSourceID] {
		return databaseContainerPickerItem{}, false
	}
	judge := reader.judge
	page, err := reader.opens(candidate)
	// dropped read: a picker's list only; unread, the database isn't offered this time, never one closed
	if err != nil || page.Workspace.OwnerID != workspace.OwnerID ||
		page.Workspace.WorkspaceID != workspaceID {
		return databaseContainerPickerItem{}, false
	}
	// dropped read: a picker's list only; unread, the database isn't offered this time, never one closed
	if trashed, err := pageInTrashPath(judge, candidate.PageID); err != nil || trashed {
		return databaseContainerPickerItem{}, false
	}
	alone := page.DatabaseOnly != ""
	if candidate.byPlace {
		if alone { // its place is closed to them
			return databaseContainerPickerItem{}, false
		}
		held, err := databaseContainerPickerPlaceHolds(judge, reader.id, page.Page, cmp.Or(candidate.listedAs, candidate.Title), keywords)
		if err != nil || !held {
			return databaseContainerPickerItem{}, false
		}
	}
	view := struct {
		Type   string `db:"type"`
		Name   string `db:"name"`
		Config string `db:"config"`
	}{Type: graphViewTypeTable, Config: "{}"}
	// A source its database shows no view of, its last deleted, is linked as
	// a new table.
	if candidate.ViewID != "" {
		// dropped read: a picker's list only; unread, the view isn't offered this time
		if err := judge.DB().NewQuery(`
			SELECT [[type]], [[name]], [[config]] FROM {{leafen_database_views}} WHERE [[id]]={:id}
		`).Bind(dbx.Params{"id": candidate.ViewID}).One(&view); err != nil {
			return databaseContainerPickerItem{}, false
		}
	}
	pageTitle := ""
	if !alone {
		pageTitle = page.Page.GetString("title")
	}
	return databaseContainerPickerItem{
		ID: candidate.ID, PageID: candidate.PageID, SharedAlone: alone,
		PageTitle: pageTitle, DataSourceID: candidate.DataSourceID,
		ViewID: candidate.ViewID, ViewType: view.Type, ViewName: view.Name,
		ViewConfig: json.RawMessage(view.Config), Title: candidate.Title,
	}, true
}

// fillDatabaseContainerPickerPageKinds says each found source's page's kind.
func fillDatabaseContainerPickerPageKinds(app core.App, closer func() searchMentionCloser, items []databaseContainerPickerItem) error {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if !item.SharedAlone {
			ids = append(ids, item.PageID)
		}
	}
	kinds, err := loadPageNameKinds(app, closer, ids)
	if err != nil {
		return err
	}
	for index := range items {
		if items[index].SharedAlone {
			continue
		}
		named, found := kinds[items[index].PageID]
		if !found {
			named = pageNameKind{Kind: pageKindPage}
		}
		items[index].PageKind, items[index].ViewBlock = named.Kind, named.ViewBlock
	}
	return nil
}

// fillDatabaseContainerPickerSourceTitles names, for each found source whose
// database holds several, every source naming that database in its order —
// one it shows from another database among them, marked so — and an inline
// one's own name; one sent to the trash with its views doesn't count, as it
// doesn't for its database's name (databaseNamingSources).
func fillDatabaseContainerPickerSourceTitles(app core.App, closer func() searchMentionCloser, response *databaseContainerPickerResponse) error {
	if len(response.Items) == 0 {
		return nil
	}
	seen := map[string]bool{}
	ids := []any{}
	for _, item := range response.Items {
		if !seen[item.ID] {
			seen[item.ID] = true
			ids = append(ids, item.ID)
		}
	}
	titles, several, err := databaseContainerPickerNamingTitles(app, closer, ids)
	if err != nil {
		return err
	}
	names, err := inlineDatabaseNamesOfSeveral(app, closer, several)
	if err != nil {
		return err
	}
	for index := range response.Items {
		if own := titles[response.Items[index].ID]; len(own) > 1 {
			response.Items[index].SourceTitles = own
		}
		response.Items[index].DatabaseTitle = containerNameSaidNow(app, response.Items[index].ID, names[response.Items[index].ID])
	}
	return nil
}
