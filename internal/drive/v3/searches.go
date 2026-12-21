package v3

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

// What a person searched for lately, which the search box offers again as
// the original's does: kept with the person, not in the browser, so it is
// there on their other devices and leaves nothing behind where they log out.
// How many it shows, keeps and how long one may be are the contract's bounds.

func (api *API) searchesRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(searchesListHTTPMethod+" "+searchesListPath, api.listSearches)
	handle(searchesKeepHTTPMethod+" "+searchesKeepPath, api.keepSearch)
	handle(searchesForgetHTTPMethod+" "+searchesForgetPath, api.forgetSearches)
}

func (api *API) listSearches(response http.ResponseWriter, request *http.Request, person member) {
	texts, err := idsOf(request.Context(), api.store.DB(), `SELECT text FROM recent_searches WHERE user_id = ? ORDER BY time DESC LIMIT ?`,
		person.UserID, searchesShown)
	if err != nil {
		writeBackendError(response)
		return
	}
	if texts == nil {
		texts = []string{}
	}
	writeJSON(response, http.StatusOK, written(searchListWire{Searches: texts}))
}

func (api *API) keepSearch(response http.ResponseWriter, request *http.Request, person member) {
	var wanted searchWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	text := strings.TrimSpace(wanted.Text)
	if text == "" || utf8.RuneCountInString(text) > searchMost {
		writeInvalid(response, "Give text, the search, of at most 500 letters.")
		return
	}
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO recent_searches (user_id, text, time) VALUES (?, ?, ?)
		ON CONFLICT (user_id, text) DO UPDATE SET time = excluded.time`, person.UserID, text, Now()); err == nil {
		_, err = tx.ExecContext(ctx, `DELETE FROM recent_searches WHERE user_id = ?1 AND text IN
			(SELECT text FROM recent_searches WHERE user_id = ?1 ORDER BY time DESC LIMIT -1 OFFSET ?2)`, person.UserID, searchesKept)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

// forgetSearches lets one search go (text), or all.
func (api *API) forgetSearches(response http.ResponseWriter, request *http.Request, person member) {
	text := request.URL.Query().Get("text")
	if _, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM recent_searches WHERE user_id = ? AND (? = '' OR text = ?)`,
		person.UserID, text, text); err != nil {
		writeBackendError(response)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
