package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/servedfiles"
)

// A matter's saved searches, and looking into a file one found.

// readFound answers the content of a file for a matter, there or deleted, as
// it last was: the administrator looks into what a search found, which is
// told in the log.
func (api *API) readFound(response http.ResponseWriter, request *http.Request, _ member) {
	ctx, id := request.Context(), request.PathValue("fileId")
	matter, err := api.matterOf(ctx, request.PathValue("matter"), true)
	if err != nil {
		writeFailure(response, err)
		return
	}
	name, mimeType, modified, blob, err := api.foundContent(ctx, id)
	if err != nil {
		writeFailure(response, notFound(id))
		return
	}
	content, ok := api.openKey(response, request, blob)
	if !ok {
		return
	}
	defer content.Close()
	api.tellLog(ctx, "VIEW_MATTER_FILE", "MATTER_NAME", matter.Name, "FILE_NAME", name)
	servedfiles.ServeSignedIn(response, request, servedFile(name, mimeType, modified), content)
}

func (api *API) listQueries(response http.ResponseWriter, request *http.Request, _ member) {
	rows, err := api.store.DB().QueryContext(request.Context(), `SELECT id, name, query, created_time FROM vault_queries WHERE matter_id = ? ORDER BY created_time DESC`, request.PathValue("matter"))
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	saved := []map[string]any{}
	for rows.Next() {
		var id, name, query, created string
		if err := rows.Scan(&id, &name, &query, &created); err != nil {
			writeBackendError(response)
			return
		}
		saved = append(saved, map[string]any{"savedQueryId": id, "displayName": name, "query": json.RawMessage(query), "createTime": created})
	}
	writeJSON(response, http.StatusOK, map[string]any{"savedQueries": saved})
}

// namedQuery reads a query sent with a name, for saving it or exporting what
// it finds.
func (api *API) namedQuery(ctx context.Context, request *http.Request) (matter matterOut, name string, query vaultQuery, search vaultSearch, err error) {
	var wanted struct {
		Name    string     `json:"name"`
		Display string     `json:"displayName"`
		Query   vaultQuery `json:"query"`
	}
	if err := readJSON(request.Body, &wanted); err != nil {
		return matter, "", query, search, invalid("Invalid JSON payload received.")
	}
	if name = strings.TrimSpace(wanted.Name + wanted.Display); name == "" || utf8.RuneCountInString(name) > ruleNameMost {
		return matter, "", query, search, invalid("Give it a name of up to 100 characters.")
	}
	if matter, err = api.matterOf(ctx, request.PathValue("matter"), true); err != nil {
		return matter, "", query, search, err
	}
	search, err = api.prepareSearch(ctx, matter.ID, wanted.Query)
	return matter, name, wanted.Query, search, err
}

func (api *API) saveQuery(response http.ResponseWriter, request *http.Request, _ member) {
	ctx := request.Context()
	matter, name, query, _, err := api.namedQuery(ctx, request)
	id, now := NewID(), Now()
	if err == nil {
		text, _ := json.Marshal(query)
		_, err = api.store.DB().ExecContext(ctx, `INSERT INTO vault_queries (id, matter_id, name, query, created_time) VALUES (?, ?, ?, ?, ?)`, id, matter.ID, name, string(text), now)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"savedQueryId": id, "displayName": name, "query": query, "createTime": now})
}

func (api *API) deleteQuery(response http.ResponseWriter, request *http.Request, _ member) {
	api.changeAlert(response, request, `DELETE FROM vault_queries WHERE id = ? AND matter_id = ?`, request.PathValue("query"), request.PathValue("matter"))
}
