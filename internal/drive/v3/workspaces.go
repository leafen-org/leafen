package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// Workspaces are a person's sets of files they are working on: Leafen's
// resource beside Google's (Google Drive has them, its API doesn't). A
// workspace points at files; each stays in its one place, and a file the
// person may no longer see doesn't show in it.

type workspaceInput struct {
	Name   *string `json:"name"`
	Hidden *bool   `json:"hidden"`
	FileID string  `json:"fileId"`
}

func workspaceResource(id, name, created, modified string, hidden bool, files []string) map[string]any {
	return map[string]any{"kind": "drive#workspace", "id": id, "name": name, "hidden": hidden,
		"createdTime": created, "modifiedTime": modified, "fileCount": len(files), "fileIds": files}
}

const workspaceSelect = `SELECT w.id, w.name, w.created_time, w.modified_time, w.hidden,
	(SELECT json_group_array(i.file_id) FROM workspace_items i WHERE i.workspace_id = w.id) FROM workspaces w`

// scanWorkspace reads a workspace, with those of its files that seen has.
func scanWorkspace(row scanner, seen map[string]bool) (map[string]any, error) {
	var id, name, created, modified string
	var hidden bool
	var held []byte
	if err := row.Scan(&id, &name, &created, &modified, &hidden, &held); err != nil {
		return nil, err
	}
	files := []string{}
	if err := json.Unmarshal(held, &files); err != nil {
		return nil, err
	}
	files = slices.DeleteFunc(files, func(file string) bool { return !seen[file] })
	return workspaceResource(id, name, created, modified, hidden, files), nil
}

// seenInWorkspaces are the files in a person's workspaces, of one of them
// with id, that the person may see now: one no longer shared with them stays
// where they put it, unsaid, and is there again once it is shared again.
func (api *API) seenInWorkspaces(ctx context.Context, person member, id string) (map[string]bool, error) {
	db := api.store.DB()
	ids, err := idsOf(ctx, db, `SELECT DISTINCT i.file_id FROM workspace_items i JOIN workspaces w ON w.id = i.workspace_id
		WHERE w.user_id = ? AND (? = '' OR w.id = ?)`, person.UserID, id, id)
	if err != nil {
		return nil, err
	}
	seen, held := map[string]bool{}, api.rolesOf(db, person)
	for _, file := range ids {
		on, err := held.on(ctx, file)
		if err != nil {
			return nil, err
		}
		seen[file] = on.role != ""
	}
	return seen, nil
}

func (api *API) listWorkspaces(response http.ResponseWriter, request *http.Request, person member) {
	hidden := ""
	if request.URL.Query().Get("includeHidden") != "true" {
		hidden = " AND w.hidden = 0"
	}
	seen, err := api.seenInWorkspaces(request.Context(), person, "")
	if err != nil {
		writeBackendError(response)
		return
	}
	rows, err := api.store.DB().QueryContext(request.Context(), workspaceSelect+` WHERE w.user_id = ?`+hidden+`
		ORDER BY w.modified_time DESC`, person.UserID)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	list := []any{}
	for rows.Next() {
		workspace, err := scanWorkspace(rows, seen)
		if err != nil {
			writeBackendError(response)
			return
		}
		list = append(list, workspace)
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, map[string]any{"kind": "drive#workspaceList", "workspaces": list})
}

func (api *API) createWorkspace(response http.ResponseWriter, request *http.Request, person member) {
	var wanted workspaceInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Name == nil || blankName(*wanted.Name) {
		writeInvalid(response, "A workspace needs a name.")
		return
	}
	id, now := NewID(), Now()
	if _, err := api.store.DB().ExecContext(request.Context(), `INSERT INTO workspaces (id, user_id, name, created_time,
		modified_time) VALUES (?, ?, ?, ?, ?)`, id, person.UserID, strings.TrimSpace(*wanted.Name), now, now); err != nil {
		writeBackendError(response)
		return
	}
	api.answerWorkspace(response, request, person, id)
}

// ownWorkspace says whether a workspace is the person's.
func (api *API) ownWorkspace(ctx context.Context, person member, id string) (bool, error) {
	var owned bool
	err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workspaces WHERE id = ? AND user_id = ?)`,
		id, person.UserID).Scan(&owned)
	return owned, err
}

func (api *API) answerWorkspace(response http.ResponseWriter, request *http.Request, person member, id string) {
	seen, err := api.seenInWorkspaces(request.Context(), person, id)
	if err != nil {
		writeBackendError(response)
		return
	}
	workspace, err := scanWorkspace(api.store.DB().QueryRowContext(request.Context(),
		workspaceSelect+` WHERE w.id = ? AND w.user_id = ?`, id, person.UserID), seen)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Workspace not found: "+id+".")
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	writeFields(response, "*", workspace)
}

// workspaceOf answers for a workspace that isn't the person's, saying
// whether the method goes on.
func (api *API) workspaceOf(response http.ResponseWriter, request *http.Request, person member) (string, bool) {
	id := request.PathValue("workspaceId")
	owned, err := api.ownWorkspace(request.Context(), person, id)
	if err != nil {
		writeBackendError(response)
		return "", false
	}
	if !owned {
		writeError(response, http.StatusNotFound, "notFound", "Workspace not found: "+id+".")
		return "", false
	}
	return id, true
}

func (api *API) updateWorkspace(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := api.workspaceOf(response, request, person)
	if !ok {
		return
	}
	var wanted workspaceInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	db := api.store.DB()
	ctx := request.Context()
	if wanted.Name != nil {
		if blankName(*wanted.Name) {
			writeInvalid(response, "A workspace needs a name.")
			return
		}
		if _, err := db.ExecContext(ctx, `UPDATE workspaces SET name = ?, modified_time = ? WHERE id = ?`,
			strings.TrimSpace(*wanted.Name), Now(), id); err != nil {
			writeBackendError(response)
			return
		}
	}
	if wanted.Hidden != nil {
		if _, err := db.ExecContext(ctx, `UPDATE workspaces SET hidden = ? WHERE id = ?`, boolInt(*wanted.Hidden), id); err != nil {
			writeBackendError(response)
			return
		}
	}
	api.answerWorkspace(response, request, person, id)
}

func (api *API) deleteWorkspace(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := api.workspaceOf(response, request, person)
	if !ok {
		return
	}
	if _, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM workspaces WHERE id = ?`, id); err != nil {
		writeBackendError(response)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}

func (api *API) listWorkspaceFiles(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := api.workspaceOf(response, request, person)
	if !ok {
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	rows, err := db.QueryContext(ctx, fileSelect+` JOIN workspace_items i ON i.file_id = f.id AND i.workspace_id = ?
		ORDER BY i.added_time DESC`, person.UserID, id)
	if err != nil {
		writeBackendError(response)
		return
	}
	var items []*file
	for rows.Next() {
		item, err := scanFile(rows)
		if err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		items = append(items, item)
	}
	rows.Close()
	list, held := []*fileWire{}, api.rolesOf(db, person)
	for _, item := range items {
		role, err := held.of(ctx, item)
		if err != nil {
			writeBackendError(response)
			return
		}
		if role != "" {
			resource, err := api.resourceOf(ctx, person, item, role, held)
			if err != nil {
				writeBackendError(response)
				return
			}
			list = append(list, resource)
		}
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "kind,files(" + defaultFileFields + ")"
	}
	writeFields(response, fields, fileListWire{Kind: "drive#fileList", Files: list})
}

// workspaceMost is how many files a workspace holds, as the original's.
const workspaceMost = 25

func (api *API) addWorkspaceFile(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := api.workspaceOf(response, request, person)
	if !ok {
		return
	}
	var wanted workspaceInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.FileID == "" {
		writeInvalid(response, "Name the file to add: fileId.")
		return
	}
	ctx := request.Context()
	item, _, err := api.find(ctx, api.store.DB(), person, wanted.FileID, "reader")
	if !api.answerFind(response, wanted.FileID, err) {
		return
	}
	// A workspace holds workspaceMost files at most, as the original's: the count is
	// read in the write that adds, so two adds at once can't pass it together. What the
	// person counts is what they see in it: in a full one, the file they put there
	// longest ago and may no longer see gives its place.
	if err := api.roomInWorkspace(ctx, person, id, item.ID); err != nil {
		writeBackendError(response)
		return
	}
	added, err := api.store.DB().ExecContext(ctx, `INSERT INTO workspace_items (workspace_id, file_id, added_time)
		SELECT ?, ?, ? WHERE (SELECT COUNT(*) FROM workspace_items WHERE workspace_id = ?) < ?
		ON CONFLICT DO NOTHING`, id, item.ID, Now(), id, workspaceMost)
	if err != nil {
		writeBackendError(response)
		return
	}
	if rows, _ := added.RowsAffected(); rows == 0 {
		var there int
		if err := api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM workspace_items WHERE workspace_id = ? AND file_id = ?`,
			id, item.ID).Scan(&there); err != nil {
			writeBackendError(response)
			return
		}
		if there == 0 {
			writeError(response, http.StatusBadRequest, "workspaceFull", "A workspace holds at most "+itoa(workspaceMost)+" files.")
			return
		}
	}
	_, _ = api.store.DB().ExecContext(ctx, `UPDATE workspaces SET modified_time = ? WHERE id = ?`, Now(), id)
	api.answerWorkspace(response, request, person, id)
}

// roomInWorkspace makes room for a file in a workspace full with some its
// person may no longer see.
func (api *API) roomInWorkspace(ctx context.Context, person member, id, file string) error {
	seen, err := api.seenInWorkspaces(ctx, person, id)
	if _, there := seen[file]; err != nil || there || len(seen) < workspaceMost {
		return err
	}
	unseen := []string{}
	for each, sees := range seen {
		if !sees {
			unseen = append(unseen, each)
		}
	}
	list, _ := json.Marshal(unseen)
	_, err = api.store.DB().ExecContext(ctx, `DELETE FROM workspace_items WHERE workspace_id = ?1 AND file_id = (SELECT file_id FROM workspace_items
		WHERE workspace_id = ?1 AND file_id IN (SELECT value FROM json_each(?2)) ORDER BY added_time LIMIT 1)
		AND (SELECT COUNT(*) FROM workspace_items WHERE workspace_id = ?1) >= ?3`, id, string(list), workspaceMost)
	return err
}

func (api *API) removeWorkspaceFile(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := api.workspaceOf(response, request, person)
	if !ok {
		return
	}
	if _, err := api.store.DB().ExecContext(request.Context(), `DELETE FROM workspace_items WHERE workspace_id = ? AND file_id = ?`,
		id, request.PathValue("fileId")); err != nil {
		writeBackendError(response)
		return
	}
	response.WriteHeader(http.StatusNoContent)
}
