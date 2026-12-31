package app

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An open page shows rows from databases on other pages: the sources its
// linked databases show and the ones its relations point to. Those rows
// change on their own pages, so the page asks for the latest change of each
// such page the reader can still read, whether it is in the trash, and whether
// a database it shows of it is being taken back there (undo_hold_apart.go),
// and reads its graph again when one moves, goes to the trash or comes back,
// is held so or is back, or a page leaves the list: a linked database of a
// page in the trash, or one being taken back, shows its rows to read only
// (content_graph_window.go). What is back says so nowhere else: it goes back
// part by part, and its hold ends after the last.

type contentGraphExternalRevision struct {
	PageID   string `json:"pageId" db:"page_id"`
	Revision int64  `json:"revision" db:"revision"`
	InTrash  bool   `json:"inTrash,omitzero" db:"-"`
	Held     bool   `json:"held,omitzero" db:"-"`
}

type contentGraphExternalRevisions struct {
	Pages []contentGraphExternalRevision `json:"pages"`
}

func readContentGraphExternalRevisions(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	response, err := loadContentGraphExternalRevisions(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("id")))
	if err != nil {
		return writeGraphError(event, err, "read", errorCodeGraphReadFailed, "Couldn't load the content.")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

func loadContentGraphExternalRevisions(app core.App, principalID, pageID string) (contentGraphExternalRevisions, error) {
	response := contentGraphExternalRevisions{Pages: []contentGraphExternalRevision{}}
	current, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return response, graphNotFoundError()
	}
	if err != nil {
		return response, err
	}
	scope, err := authorizeLinkedDatabaseReadScope(app, principalID, current, pageID)
	if err != nil {
		return response, err
	}
	pages := map[string]struct{}{}
	for _, page := range scope.sourceContainerPages {
		pages[page] = struct{}{}
	}
	// A page read by the items of its databases the reader opens alone moves
	// on as those do: its own position would tell them of every other change.
	alone, err := scope.rowsAloneRevisions(app)
	if err != nil {
		return response, err
	}
	for _, page := range scope.relationSourcePages {
		pages[page] = struct{}{}
	}
	delete(pages, pageID)
	if len(pages) == 0 {
		return response, nil
	}
	ids := make([]string, 0, len(pages))
	for page := range pages {
		ids = append(ids, page)
	}
	sort.Strings(ids)
	encoded, _ := json.Marshal(ids)
	if err := app.DB().NewQuery(`
		SELECT [[value]] AS [[page_id]], COALESCE((
			SELECT MAX([[mutation]].[[cursor]]) FROM {{leafen_graph_mutations}} AS [[mutation]]
			WHERE [[mutation]].[[owner]] = {:owner} AND [[mutation]].[[page_id]] = [[pages]].[[value]]
		), 0) AS [[revision]]
		FROM json_each({:pages}) AS [[pages]] ORDER BY [[value]]
	`).Bind(dbx.Params{"owner": current.Workspace.OwnerID, "pages": string(encoded)}).All(&response.Pages); err != nil {
		return response, err
	}
	held := setOf(slices.Collect(maps.Values(scope.heldApart)))
	trashed, err := loadPageTrashEffects(app, ids)
	for index, page := range response.Pages {
		if revision, only := alone[page.PageID]; only {
			response.Pages[index].Revision = revision
		}
		_, response.Pages[index].InTrash = trashed[page.PageID]
		response.Pages[index].Held = held[page.PageID]
	}
	return response, err
}
