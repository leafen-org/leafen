package v3

import (
	"encoding/base64"
	"net/http"
	"strings"
)

// Lists of what was made, newest first — a person's imports, the
// organization's moves from other drives — go a page at a time to their
// end: a pageToken names the last one given, by when it was made and its
// ID, and the next page goes on after it, so none is left out of the list
// however many there are.

// newestPage reads pageSize (most when none is given) and pageToken: the
// condition, on the rows' created and id columns, that picks those after
// the token, and its arguments.
func newestPage(response http.ResponseWriter, request *http.Request, most int, created, id string) (int, string, []any, bool) {
	size, ok := pageSizeOf(response, request, most)
	if !ok {
		return 0, "", nil, false
	}
	token := request.URL.Query().Get("pageToken")
	if token == "" {
		return size, "", nil, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	when, which, found := strings.Cut(string(raw), "\x00")
	if err != nil || !found {
		writeInvalid(response, "Invalid Value")
		return 0, "", nil, false
	}
	return size, ` AND (` + created + ` < ? OR ` + created + ` = ? AND ` + id + ` > ?)`, []any{when, when, which}, true
}

// newestToken is the pageToken the page after a row goes on from.
func newestToken(created, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(created + "\x00" + id))
}
