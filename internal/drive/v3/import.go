package v3

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
)

// Importing what another drive exported: the ZIPs Google Takeout, Dropbox,
// OneDrive or SharePoint give of a person's files, unpacked into a folder of
// their own in My Drive or a shared drive — folders, names, last-changed
// times, each file's bytes as they were — with where each came from kept on
// the item (origin_). The same import again brings only what changed since,
// into the same folder; what couldn't come is reported, never left out
// unsaid.
//
// An import is the server's work, not a request's: the person's window sends
// the ZIPs in pieces (import_receive.go) and the server unpacks them on its
// own (import_run.go), so it goes on with the window closed and, after the
// server starts again, from where it was. The person follows it, stops it,
// lets it go on and reads what it left out here.

// ImportPath is where the drive answers imports.
const ImportPath = "/drive/import/v1/"

// importSources are the drives an import comes from, by the name their
// import's folder takes.
var importSources = map[string]string{
	"googleDrive": "Google Drive", "dropbox": "Dropbox", "oneDrive": "OneDrive", "sharePoint": "SharePoint",
}

// archivesMost is how many ZIPs one import takes: Takeout cuts a large
// export into many.
const archivesMost = 500

func (api *API) importRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle("GET "+ImportPath+"imports", api.listImports)
	handle("POST "+ImportPath+"imports", api.createImport)
	handle("GET "+ImportPath+"imports/{importId}", api.getImport)
	handle("DELETE "+ImportPath+"imports/{importId}", api.dismissImport)
	handle("POST "+ImportPath+"imports/{importId}/stop", api.stopImport)
	handle("POST "+ImportPath+"imports/{importId}/resume", api.resumeImport)
	handle("GET "+ImportPath+"imports/{importId}/failures", api.importFailures)
	handle("PUT "+ImportPath+"imports/{importId}/archives/{seq}", api.receiveArchive)
	handle("POST "+ImportPath+"imports/{importId}/finish", api.finishImport)
	handle("POST "+ImportPath+"imports/{importId}/door", api.newDoor)
	handle("GET "+ImportPath+"imports/{importId}/check", api.checkImport)
	handle("GET "+ImportPath+"imports/{importId}/shares", api.importShares)
	handle("POST "+ImportPath+"imports/{importId}/shares", api.makeShares)
	handle("GET "+ImportPath+"folders", api.importFolders)
	handle("GET "+ImportPath+"guide", api.importGuide)
	api.migrationRoutes(handle)
	api.doorRoutes()
}

// importArchiveInput is a ZIP an import is asked to take: one to be sent to
// the import, by its name and size, or a file already in the drive.
type importArchiveInput struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	FileID string `json:"fileId"`
	// Remove deletes the drive's ZIP once the import is done.
	Remove bool `json:"remove"`
}

// importInput is an import as it is asked for: from where (source), the
// ZIPs — or list, for what comes one by one by a list — and the folder it
// goes in: parentId, in which it has a folder of its own, the one an earlier
// import of the source made there unless newFolder asks for another; or
// folderId, an earlier import's folder wherever it is. door asks for an
// address that takes it with no sign-in (import_door.go).
type importInput struct {
	Source    string               `json:"source"`
	ParentID  string               `json:"parentId"`
	FolderID  string               `json:"folderId"`
	NewFolder bool                 `json:"newFolder"`
	Archives  []importArchiveInput `json:"archives"`
	List      bool                 `json:"list"`
	Door      bool                 `json:"door"`

	// migration and line are the organization's move it is part of
	// (data_migration.go), "" for a person's own.
	migration string
	line      int
}

func (api *API) createImport(response http.ResponseWriter, request *http.Request, person member) {
	var wanted importInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id, more, err := api.startImport(request.Context(), person, wanted)
	if err != nil {
		writeFailure(response, err)
		return
	}
	api.answerImportWith(response, request, person, id, more)
}

// startImport makes an import of a person's, answering its ID and what of it
// is told this once (openDoor).
func (api *API) startImport(ctx context.Context, person member, wanted importInput) (string, map[string]any, error) {
	if _, known := importSources[wanted.Source]; !known {
		return "", nil, invalid("Unknown source: " + wanted.Source + ". It is one of googleDrive, dropbox, oneDrive and sharePoint.")
	}
	way := "archives"
	if wanted.List {
		way = "list"
	}
	if wanted.List == (len(wanted.Archives) > 0) || len(wanted.Archives) > archivesMost {
		return "", nil, invalid(fmt.Sprintf("An import takes 1 to %d archives, each by its name and size or by the fileId of a ZIP in the drive, or list true for what comes by a list.", archivesMost))
	}
	if err := api.mayMakeFiles(ctx, person.UserID); err != nil {
		return "", nil, err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return "", nil, err
	}
	defer tx.Rollback()
	parentID, folderID, err := api.importPlace(ctx, tx, person, wanted.Source, wanted.ParentID, wanted.FolderID, wanted.NewFolder)
	if err != nil {
		return "", nil, err
	}
	made := folderID != ""
	if !made {
		folderID = NewID()
	}
	id, now := NewID(), Now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO imports (id, user_id, source, way, state, parent_id, folder_id, made, created_time, updated_time, migration_id, line)
		VALUES (?, ?, ?, ?, 'receiving', ?, ?, ?, ?, ?, ?, ?)`, id, person.UserID, wanted.Source, way, parentID, folderID, boolInt(made), now, now,
		wanted.migration, wanted.line); err != nil {
		return "", nil, err
	}
	for seq, archive := range wanted.Archives {
		if err := api.addArchive(ctx, tx, person, id, seq, archive); err != nil {
			return "", nil, err
		}
	}
	more := map[string]any{}
	if wanted.Door {
		err = openDoor(ctx, tx, person, id, more)
	}
	if err == nil {
		err = importReceived(ctx, tx, id)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		return "", nil, err
	}
	api.importSoon()
	return id, more, nil
}

// findError is find's error as a write answers it.
func findError(id string, err error) error {
	switch {
	case errors.Is(err, errNotFound):
		return notFound(id)
	case errors.Is(err, errInsufficient):
		return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
	}
	return err
}

// addArchive keeps one of an import's ZIPs: an upload to come, or the bytes
// a file of the drive has now.
func (api *API) addArchive(ctx context.Context, q querier, person member, importID string, seq int, archive importArchiveInput) error {
	if archive.FileID == "" {
		if archive.Size <= 0 {
			return invalid("Each archive needs its size in bytes.")
		}
		if strings.TrimSpace(archive.Name) == "" {
			return invalid("Each archive needs its name.")
		}
		upload := NewID()
		if _, err := q.ExecContext(ctx, `INSERT INTO uploads (id, user_id, metadata, content_type, content_length, created_time)
			VALUES (?, ?, '{}', 'application/zip', ?, ?)`, upload, person.UserID, archive.Size, Now()); err != nil {
			return err
		}
		_, err := q.ExecContext(ctx, `INSERT INTO import_archives (import_id, seq, name, size, upload_id) VALUES (?, ?, ?, ?, ?)`,
			importID, seq, archive.Name, archive.Size, upload)
		return err
	}
	file, role, err := api.find(ctx, q, person, archive.FileID, "reader")
	if err != nil {
		return findError(archive.FileID, err)
	}
	// Unpacking puts its content in the person's drive, as a copy does.
	if !mayTakeContent(file, role) {
		return forbidden("cannotCopyFile", "This file can't be copied by the user.")
	}
	if file.isFolder() || !file.HeadRevision.Valid || !file.Size.Valid {
		return invalid("The archive must be a ZIP file.")
	}
	var blob string
	if err := q.QueryRowContext(ctx, `SELECT blob FROM revisions WHERE id = ?`, file.HeadRevision.String).Scan(&blob); err != nil {
		return err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO import_archives (import_id, seq, name, size, file_id, blob, remove) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		importID, seq, file.Name, file.Size.Int64, file.ID, blob, boolInt(archive.Remove))
	return err
}

// archiveWaits is the SQL condition, on an import's archive a, for one still
// coming: not unpacked, and not all of its bytes in.
const archiveWaits = `a.done = 0 AND a.upload_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM uploads u WHERE u.id = a.upload_id AND u.received >= a.size)`

// importReceived notes that an import's archives are all in, once they are:
// nothing is left to send. What comes by a list ends when its sender says so
// (finishImport).
func importReceived(ctx context.Context, q querier, importID string) error {
	_, err := q.ExecContext(ctx, `UPDATE imports SET state = 'waiting', updated_time = ? WHERE id = ? AND state = 'receiving' AND way = 'archives'
		AND NOT EXISTS (SELECT 1 FROM import_archives a WHERE a.import_id = imports.id AND `+archiveWaits+`)`, Now(), importID)
	return err
}

func (api *API) answerImport(response http.ResponseWriter, request *http.Request, person member, id string) {
	api.answerImportWith(response, request, person, id, nil)
}

// answerImportWith answers an import with more beside what is kept of it.
func (api *API) answerImportWith(response http.ResponseWriter, request *http.Request, person member, id string, more map[string]any) {
	one, err := api.importOf(request.Context(), api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	resource, err := api.importResource(request.Context(), one)
	if err == nil && one.door {
		// Read for one import alone: it looks at all its list names.
		resource["plan"], err = api.plan(request.Context(), one)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	maps.Copy(resource, more)
	writeJSON(response, http.StatusOK, resource)
}

func (api *API) getImport(response http.ResponseWriter, request *http.Request, person member) {
	api.answerImport(response, request, person, request.PathValue("importId"))
}

// importsListed is how many of their imports a person reads at once, when
// they don't say (pageSize).
const importsListed = 50

// listImports answers the person's imports, newest first, a page at a time
// to their end (newestPage); with open=true those still shown to them: the
// ones going on and the ended ones they haven't put away.
func (api *API) listImports(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	// What an administrator brings them by a move of the organization's is followed there.
	query := importSelect + ` WHERE i.user_id = ? AND i.migration_id = ''`
	if request.URL.Query().Get("open") == "true" {
		query += ` AND i.dismissed = 0`
	}
	size, after, afterArgs, ok := newestPage(response, request, importsListed, "i.created_time", "i.id")
	if !ok {
		return
	}
	args := append([]any{person.UserID}, afterArgs...)
	rows, err := api.store.DB().QueryContext(ctx, query+after+` ORDER BY i.created_time DESC, i.id LIMIT ?`, append(args, size+1)...)
	if err != nil {
		writeBackendError(response)
		return
	}
	var all []*importRow
	for rows.Next() {
		one, err := scanImport(rows)
		if err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		all = append(all, one)
	}
	rows.Close()
	answer := map[string]any{"kind": "drive#importList"}
	if len(all) > size {
		all = all[:size]
		answer["nextPageToken"] = newestToken(all[size-1].created, all[size-1].id)
	}
	list := []any{}
	for _, one := range all {
		resource, err := api.importResource(ctx, one)
		if err != nil {
			writeBackendError(response)
			return
		}
		list = append(list, resource)
	}
	answer["imports"] = list
	writeJSON(response, http.StatusOK, answer)
}

// stopImport stops an import where it is: what came stays, and it can go on.
func (api *API) stopImport(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	ctx := request.Context()
	if _, err := api.importOf(ctx, api.store.DB(), person, id); err != nil {
		writeFailure(response, err)
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET state = 'stopped', reason = '', updated_time = ?
		WHERE id = ? AND state IN ('receiving', 'waiting', 'running')`, Now(), id); err != nil {
		writeBackendError(response)
		return
	}
	api.importing.stop(id)
	api.answerImport(response, request, person, id)
}

// resumeImport lets a stopped import go on from where it was.
func (api *API) resumeImport(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if one.state == "stopped" {
		var gone bool
		if err := api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_archives a WHERE a.import_id = ? AND a.done = 0
			AND a.upload_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM uploads u WHERE u.id = a.upload_id))`, id).Scan(&gone); err != nil {
			writeBackendError(response)
			return
		}
		if gone {
			writeFailure(response, &apiError{status: http.StatusConflict, reason: "archivesGone", message: importReason("archivesGone")})
			return
		}
		// Back to its archives still to come, or, all in, to its turn.
		_, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET state = 'receiving', reason = '', dismissed = 0, updated_time = ?
			WHERE id = ? AND state = 'stopped'`, Now(), id)
		if err == nil {
			err = importReceived(ctx, api.store.DB(), id)
		}
		if err != nil {
			writeBackendError(response)
			return
		}
		api.importSoon()
	}
	api.answerImport(response, request, person, id)
}

// finishImport ends an import whose items came by a list: nothing more is
// sent, and the server writes what is left of it — the folders with nothing
// in them, what the source says of the items, and what never came.
func (api *API) finishImport(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if !one.door {
		writeInvalid(response, "An import of ZIPs ends by itself once they are all in.")
		return
	}
	if one.state == "stopped" {
		writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The import is stopped; let it go on first."})
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET state = 'waiting', updated_time = ? WHERE id = ? AND state = 'receiving'`,
		Now(), id); err != nil {
		writeBackendError(response)
		return
	}
	api.importSoon()
	api.answerImport(response, request, person, id)
}

// dismissImport puts an import away: an ended one stops being shown, and one
// that hasn't ended is given up, its archives let go of. What came stays.
func (api *API) dismissImport(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	ctx := request.Context()
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if _, err := api.store.DB().ExecContext(ctx, `UPDATE imports SET dismissed = 1, door = '', updated_time = ?,
		state = CASE WHEN state = 'done' THEN 'done' ELSE 'stopped' END WHERE id = ?`, Now(), id); err != nil {
		writeBackendError(response)
		return
	}
	api.importing.stop(id)
	if one.state != "done" {
		if err := api.dropArchives(context.WithoutCancel(ctx), id); err != nil {
			writeBackendError(response)
			return
		}
	}
	response.WriteHeader(http.StatusNoContent)
}

// dropArchives lets go of the ZIPs sent to an import.
func (api *API) dropArchives(ctx context.Context, id string) error {
	uploads, err := idsOf(ctx, api.store.DB(), `SELECT u.id FROM import_archives a JOIN uploads u ON u.id = a.upload_id WHERE a.import_id = ?`, id)
	if err != nil {
		return err
	}
	for _, upload := range uploads {
		if err := api.dropArchive(ctx, upload); err != nil {
			return err
		}
	}
	return nil
}

// dropArchive lets go of one ZIP sent to an import; "" is one in the drive.
func (api *API) dropArchive(ctx context.Context, upload string) error {
	if upload == "" {
		return nil
	}
	parts, err := api.uploadParts(ctx, upload)
	if err == nil {
		api.dropUpload(ctx, upload, parts)
	}
	return err
}
