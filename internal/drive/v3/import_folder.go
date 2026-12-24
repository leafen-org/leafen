package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
)

// importPlace is where an import goes: the folder to make its own in, and
// its own when an earlier import of the source made it, else "". The person
// must be able to add to it.
func (api *API) importPlace(ctx context.Context, q querier, person member, source, parentID, folderID string, anew bool) (string, string, error) {
	origin := "import:" + source
	if folderID != "" {
		folder, _, err := api.find(ctx, q, person, folderID, "writer")
		if err != nil {
			return "", "", findError(folderID, err)
		}
		made, err := importMade(ctx, q, folder.ID, origin)
		if err != nil {
			return "", "", err
		}
		if !made || folder.Trashed {
			return "", "", invalid("The folder isn't one an import from this source made.")
		}
		return folder.Parent.String, folder.ID, nil
	}
	if parentID == "" {
		parentID = "root"
	}
	parent, err := api.parentFor(ctx, q, person, []string{parentID})
	if err != nil {
		return "", "", err
	}
	if parent.Trashed {
		return "", "", invalid("The folder is in the trash.")
	}
	if anew {
		return parent.ID, "", nil
	}
	// Into an earlier import's own folder, it goes on there, not in one more inside it.
	made, err := importMade(ctx, q, parent.ID, origin)
	if err != nil {
		return "", "", err
	}
	if made && parent.Parent.Valid {
		return parent.Parent.String, parent.ID, nil
	}
	var earlier string
	err = q.QueryRowContext(ctx, `SELECT id FROM files WHERE parent_id = ? AND origin_source = ? AND origin_path = '' AND trashed = 0
		ORDER BY created_time DESC LIMIT 1`, parent.ID, origin).Scan(&earlier)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	return parent.ID, earlier, nil
}

// importMade says whether a folder is one an import from origin made for itself.
func importMade(ctx context.Context, q querier, id, origin string) (bool, error) {
	var made bool
	err := q.QueryRowContext(ctx, `SELECT COALESCE(origin_source = ? AND origin_path = '', 0) FROM files WHERE id = ?`, origin, id).Scan(&made)
	return made, err
}

// importFolders answers the folders earlier imports of a source made in a
// folder: an import there goes on in the newest unless told otherwise.
func (api *API) importFolders(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	source := request.URL.Query().Get("source")
	if _, known := importSources[source]; !known {
		writeInvalid(response, "Unknown source: "+source)
		return
	}
	parentID, folderID, err := api.importPlace(ctx, api.store.DB(), person, source, request.URL.Query().Get("parentId"), "", false)
	if err != nil {
		writeFailure(response, err)
		return
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT id, name, created_time FROM files WHERE (parent_id = ? OR id = ?) AND origin_source = ?
		AND origin_path = '' AND trashed = 0 ORDER BY id = ? DESC, created_time DESC LIMIT 20`, parentID, folderID, "import:"+source, folderID)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer rows.Close()
	folders := []importFolderWire{}
	for rows.Next() {
		var id, name, created string
		if err := rows.Scan(&id, &name, &created); err != nil {
			writeBackendError(response, err)
			return
		}
		folders = append(folders, importFolderWire{ID: id, Name: name, CreatedTime: created})
	}
	writeJSON(response, http.StatusOK, written(importFolderListWire{Kind: "drive#importFolderList", Folders: folders}))
}
