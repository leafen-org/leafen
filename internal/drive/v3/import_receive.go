package v3

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

// receiveArchive takes the next bytes of one of an import's archives, as a
// resumable upload does (takePart): a piece it took stays taken, so an
// upload cut off — the window closed, the network gone — goes on from where
// it was when the person gives the same file again. An empty piece with
// "Content-Range: bytes */<size>" asks how much is in. Once the last archive
// is whole, the server unpacks them; the archives are the import's alone,
// never files of the drive, and count against no one's storage.
func (api *API) receiveArchive(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	id := request.PathValue("importId")
	one, err := api.importOf(ctx, api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	seq, err := strconv.Atoi(request.PathValue("seq"))
	if err != nil {
		writeInvalid(response, "The archive's number isn't one.")
		return
	}
	var session string
	var received int64
	var length sql.NullInt64
	err = api.store.DB().QueryRowContext(ctx, `SELECT u.id, u.received, a.size FROM import_archives a JOIN uploads u ON u.id = a.upload_id
		WHERE a.import_id = ? AND a.seq = ?`, id, seq).Scan(&session, &received, &length)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "The import takes no such archive.")
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if one.state != "receiving" {
		if received == length.Int64 {
			api.answerImport(response, request, person, id)
			return
		}
		writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The import takes no more archives."})
		return
	}
	if _, in := api.takePart(response, request, session, received, length); !in {
		if request.ContentLength != 0 {
			_, _ = api.store.DB().ExecContext(ctx, `UPDATE imports SET updated_time = ? WHERE id = ? AND state = 'receiving'`, Now(), id)
		}
		return
	}
	if err := importReceived(ctx, api.store.DB(), id); err != nil {
		writeBackendError(response, err)
		return
	}
	api.importSoon()
	api.answerImport(response, request, person, id)
}
