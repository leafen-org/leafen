package v3

import (
	"context"
	"net/http"
)

// An item deleted forever, asked for by its address by someone who saw it —
// its owner, or one it was open to — is told gone for good, so the page they
// open says the file isn't there, as the original's does, where to anyone
// else it stays an item they have no access to: whether an address ever
// named something isn't told to those it never was open to.

// goneFor says whether the item id names was deleted forever and the person
// saw it.
func (api *API) goneFor(ctx context.Context, person member, id string) bool {
	var purged bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM purged_files WHERE id = ?1) AND NOT EXISTS (SELECT 1 FROM files WHERE id = ?1)`,
		id).Scan(&purged)
	return err == nil && purged && api.wasVisible(ctx, person, id)
}

// writeGone answers not found, as Google's API does, with Leafen's word that
// the item was deleted forever beside it.
func writeGone(response http.ResponseWriter, id string) {
	message := "File not found: " + id + "."
	writeJSON(response, http.StatusNotFound, map[string]any{"error": map[string]any{
		"code": http.StatusNotFound, "message": message, "leafenDeletedForever": true,
		"errors": []any{map[string]any{"domain": "global", "reason": "notFound", "message": message}},
	}})
}
