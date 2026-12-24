package v3

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// An import's door: an address that takes what is brought into that one
// import and nothing else, by a name and secret of its own instead of a
// sign-in — whoever was given them, the person's agent on their own
// computer, sends files to it by a command, so not a byte of them passes
// through the agent's conversation, nor a key of the person's lies in one.
// The address names the import, and the secret comes as Basic's password, so
// no log of the server's or of a proxy before it keeps it. The door opens
// with the import (or anew, the one before closing), takes nothing once the
// import ended, and lapses with an import nothing comes to for a week. Under
// it:
//
//   - archives/<n> takes one of the import's ZIPs whole (PUT) and says how
//     much of it is in (GET): "done", or the byte to go on from;
//   - list takes what there is at the source (import_list.go), and needed
//     answers the paths of what has to come;
//   - content takes a file's bytes by its ID at the source or its path, and
//     an earlier version's;
//   - dav/ takes files and folders as rclone and other WebDAV programs send
//     them (import_dav.go).

// DoorPath is where imports' doors are; their routes and what they carry are
// contracts/drive-import-door-wire.json's.
const DoorPath = ImportPath + "in/"

// DoorRoutes are the doors' routes that take a file's content or a list of
// all there is, as the server's body limits name them.
var DoorRoutes = []string{doorArchiveHTTPMethod + " " + doorArchivePath, importsContentHTTPMethod + " " + importsContentPath, doorDavHTTPMethod + " " + doorDavPath,
	doorListHTTPMethod + " " + doorListPath, doorListPostHTTPMethod + " " + doorListPostPath}

func (api *API) doorRoutes() {
	handle := func(pattern string, method func(http.ResponseWriter, *http.Request, *importRun, *importRow)) {
		api.mux.HandleFunc(pattern, api.door(method))
	}
	handle(doorArchiveStateHTTPMethod+" "+doorArchiveStatePath, api.archiveHeld)
	handle(doorArchiveHTTPMethod+" "+doorArchivePath, func(response http.ResponseWriter, request *http.Request, run *importRun, _ *importRow) {
		api.receiveArchive(response, request, run.person)
	})
	handle(doorListHTTPMethod+" "+doorListPath, api.receiveList)
	handle(doorListPostHTTPMethod+" "+doorListPostPath, api.receiveList)
	handle(doorNeededHTTPMethod+" "+doorNeededPath, api.listNeeded)
	handle(importsContentHTTPMethod+" "+importsContentPath, api.receiveContent)
	// WebDAV's every method; a PUT takes a file's bytes.
	handle(doorDavPath, api.serveDoorDav)
}

func doorMark(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// importDoor is where an import's door is, told once as it is opened:
// its address, and a netrc file's line with its name and secret, which a
// command reads from a file (the import's door and doorLogin).
type importDoor struct{ door, login string }

// openDoor gives an import a new door, the one before closing.
func openDoor(ctx context.Context, q querier, person member, id string) (*importDoor, error) {
	secret := NewID()
	if _, err := q.ExecContext(ctx, `UPDATE imports SET door = ? WHERE id = ?`, doorMark(secret), id); err != nil {
		return nil, err
	}
	return &importDoor{door: person.origin + DoorPath + id, login: "default login " + id + " password " + secret}, nil
}

// newDoor answers a new door for an import that goes on.
func (api *API) newDoor(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("importId")
	one, err := api.importOf(request.Context(), api.store.DB(), person, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	if one.state == "done" || one.state == "stopped" {
		writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The import has ended or stopped; let it go on first, or start another."})
		return
	}
	answer, err := openDoor(request.Context(), api.store.DB(), person, id)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerImportWith(response, request, person, id, answer)
}

// door runs a method for the import an address names, as its person, for a
// request that carries the door's secret.
func (api *API) door(method func(http.ResponseWriter, *http.Request, *importRun, *importRow)) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		defer api.Arrived()()
		ctx := request.Context()
		name, secret, _ := request.BasicAuth()
		one, err := scanImport(api.store.DB().QueryRowContext(ctx, importSelect+` WHERE i.id = ?`, request.PathValue("importId")))
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			writeBackendError(response, err)
			return
		}
		if err != nil || name != one.id || one.mark == "" || subtle.ConstantTimeCompare([]byte(one.mark), []byte(doorMark(secret))) != 1 {
			response.Header().Set("WWW-Authenticate", `Basic realm="leafen-import"`)
			writeError(response, http.StatusUnauthorized, "authError", "This address takes nothing by that name and secret: the import is gone, or has newer ones.")
			return
		}
		// What sends still asks how much is in, and hears "done", after the end.
		if (one.state == "stopped" || one.state == "done") && request.Method != http.MethodGet {
			writeFailure(response, &apiError{status: http.StatusConflict, reason: "conflict", message: "The import is stopped."})
			return
		}
		run := &importRun{api: api, id: one.id, userID: one.userID, cancel: func() {}}
		if err := run.ready(ctx, one); err != nil {
			var stop importStop
			if errors.As(err, &stop) {
				writeError(response, http.StatusForbidden, "forbidden", stop.Error())
				return
			}
			writeBackendError(response, err)
			return
		}
		if err := api.serviceAllows(ctx, run.userID, true); err != nil {
			writeFailure(response, err)
			return
		}
		method(response, request, run, one)
		if request.Method != http.MethodGet && request.Method != "PROPFIND" {
			api.indexSoon()
		}
	}
}

// archiveHeld says in a word how much of an archive is in, for a command to
// go on from: "done", or the bytes it has.
func (api *API) archiveHeld(response http.ResponseWriter, request *http.Request, run *importRun, one *importRow) {
	seq, _ := strconv.Atoi(request.PathValue("seq"))
	var received, size int64
	var done bool
	err := api.store.DB().QueryRowContext(request.Context(), `SELECT a.done, a.size, COALESCE((SELECT u.received FROM uploads u WHERE u.id = a.upload_id), 0)
		FROM import_archives a WHERE a.import_id = ? AND a.seq = ?`, one.id, seq).Scan(&done, &size, &received)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "The import takes no such archive.")
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if done || received >= size {
		_, _ = io.WriteString(response, "done\n")
		return
	}
	_, _ = fmt.Fprintln(response, received)
}

// doorFailure answers what went wrong in an import to whoever sends to it.
func doorFailure(response http.ResponseWriter, err error) {
	var stop importStop
	var refused importRefused
	switch {
	case errors.As(err, &stop):
		status := http.StatusConflict
		if stop == "storageQuotaExceeded" || stop == "serverFull" {
			status = http.StatusInsufficientStorage
		}
		writeError(response, status, string(stop), stop.Error())
	case errors.As(err, &refused):
		writeError(response, http.StatusUnprocessableEntity, string(refused), refused.Error())
	case errors.Is(err, errImportEnded):
		writeError(response, http.StatusConflict, "conflict", "The import is stopped.")
	default:
		writeFailure(response, err)
	}
}
