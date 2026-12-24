package v3

import (
	"database/sql"
	"errors"
	"net/http"
)

// copyFile answers files.copy: a new item of the person's with the same
// content, which shares the stored bytes of the one it copies. With Leafen's
// revisionId the copy is of that version, for someone who may see versions.
func (api *API) copyFile(response http.ResponseWriter, request *http.Request, person member) {
	var wanted metadata
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	wanted.ask(request.URL.Query())
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	source, role, err := api.find(ctx, tx, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	if source.isFolder() || source.isShortcut() {
		writeForbidden(response, "cannotCopyFile", "This file can't be copied.")
		return
	}
	if !mayTakeContent(source, role) {
		writeForbidden(response, "cannotCopyFile", "This file can't be copied by the user.")
		return
	}
	if wanted.Name == nil {
		name := "Copy of " + source.Name
		wanted.Name = &name
	}
	if wanted.Description == nil && wanted.LeafenDescription == nil {
		wanted.Description, wanted.LeafenDescription = source.describes()
	}
	if len(wanted.Parents) == 0 && source.Parent.Valid {
		// The copy goes beside the item copied when the person may add there.
		if parent, _, err := api.find(ctx, tx, person, source.Parent.String, "writer"); err == nil && parent.isFolder() {
			wanted.Parents = []string{parent.ID}
		}
	}
	revision := source.HeadRevision
	version := request.URL.Query().Get("revisionId")
	if version != "" {
		if !atLeast(role, "writer") {
			writeForbidden(response, "insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
			return
		}
		revision = sql.NullString{String: version, Valid: true}
	}
	var body *content
	if revision.Valid {
		found, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, source.ID, revision.String))
		if errors.Is(err, sql.ErrNoRows) && version != "" {
			writeError(response, http.StatusNotFound, "notFound", "Revision not found: "+version+".")
			return
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
		mimeType := source.MimeType
		if version != "" {
			mimeType = found.mimeType
		}
		if wanted.MimeType == nil {
			wanted.MimeType = &mimeType
		}
		body = found.content(mimeType)
	}
	if wanted.MimeType == nil {
		wanted.MimeType = &source.MimeType
	}
	if wanted.copyOf, err = api.copiedAs(ctx, tx, person, source); err != nil {
		writeBackendError(response, err)
		return
	}
	newID, err := api.insertFile(ctx, tx, person, wanted, body)
	if err == nil && body != nil {
		err = api.roomFor(ctx, tx, newID, body.size)
	}
	if err == nil {
		err = api.copyLabels(ctx, tx, person, source.ID, newID, Now())
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	if err := copyThumbnail(ctx, tx, source.ID, newID); err != nil {
		writeBackendError(response, err)
		return
	}
	if request.URL.Query().Get("copyComments") == "true" {
		if err := copyComments(ctx, tx, source.ID, newID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if body == nil {
		// An empty file stays empty.
		if _, err := tx.ExecContext(ctx, `UPDATE files SET size = 0 WHERE id = ?`, newID); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerFile(response, request, person, newID, http.StatusOK)
}
