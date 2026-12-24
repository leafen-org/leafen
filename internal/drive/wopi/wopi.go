// Package wopi is where an editor reaches a drive file it opens: the drive
// answers as a WOPI host (the protocol Microsoft published for web editors,
// which Collabora Online and others speak too). The built-in editors — Craft
// for Word, Excel and PowerPoint files, rhwp for Hangul files, both running
// in the browser — keep to the same operations through their bridge, and an
// administrator may add an outside WOPI editor for a kind. The lock is what
// keeps one person editing a file at a time: it lapses after 30 minutes
// unless the editor refreshes it, and every save becomes a new version. An
// editor proves whom it acts for with the access token the drive gives it
// for one file and one person when the file is opened, as WOPI has it; the
// drive checks that person's rights on the file at every operation.
package wopi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
)

// Root is the path the host answers under.
const Root = "/office/wopi/"

// Files is the drive as the host reaches it: each call names the editor's
// access token and the file, and answers what WOPI asks, in the records of
// the office's contract (contracts/office-wopi-wire.json).
type Files interface {
	CheckFileInfo(ctx context.Context, token, fileID string) (FileInfo, error)
	GetFile(response http.ResponseWriter, request *http.Request, token, fileID string)
	// PutFile saves new content under the lock the editor names: the
	// file's new version.
	PutFile(ctx context.Context, token, fileID, lock string, body io.Reader, size int64, request *http.Request) (version string, err error)
	// RestoreVersion makes one of the file's versions its newest again under
	// the lock the editor names, none of its bytes travelling: an operation
	// of Leafen's own beside WOPI's, for the version history of its editors.
	RestoreVersion(ctx context.Context, token, fileID, lock, revisionID string) (version string, err error)
	// Lock takes, or with oldLock moves, the file's lock; Refresh keeps it,
	// Unlock lets it go, GetLock says it ("" for none).
	Lock(ctx context.Context, token, fileID, lock, oldLock string) error
	RefreshLock(ctx context.Context, token, fileID, lock string) error
	Unlock(ctx context.Context, token, fileID, lock string) error
	// Leave is Unlock by an editor's page as it goes, with nothing the page
	// still asks of the file taken after it: the lock it asked for last may
	// come behind it.
	Leave(ctx context.Context, token, fileID, lock string) error
	GetLock(ctx context.Context, token, fileID string) (string, error)
	// LetGo takes the file's lock from another of the person's own editors —
	// a window closed with its computer, a device left on — so that they go
	// on here: an operation of Leafen's own, which never takes another's.
	LetGo(ctx context.Context, token, fileID string) error
	// PutRelativeFile saves content as a new file beside this one: name
	// suggested (a fresh name if taken) or relative (taken over only with
	// overwrite).
	PutRelativeFile(ctx context.Context, token, fileID, name string, suggested, overwrite bool, body io.Reader, size int64,
		request *http.Request) (RelativeFile, error)
	RenameFile(ctx context.Context, token, fileID, lock, name string) (string, error)
	DeleteFile(ctx context.Context, token, fileID string) error
}

// Errors the drive answers with, as WOPI answers them.
var (
	ErrToken      = errors.New("wopi: access token invalid")    // 401
	ErrNotFound   = errors.New("wopi: file not found")          // 404
	ErrTooLarge   = errors.New("wopi: file too large")          // 413
	ErrNotAllowed = errors.New("wopi: operation not permitted") // 401 for a token, as WOPI has it
	// ErrBase is a save sent as its difference from a version the drive
	// hasn't, or one that doesn't hold together: sent whole, it is saved.
	ErrBase = errors.New("wopi: no such version to add to") // 412
)

// NameTaken is the exact name a copy saved beside a file asked for, which
// another file in its folder has and isn't to be saved over: answered 409
// with that file's lock in X-WOPI-Lock ("" for none) and Valid, a free name
// near it, in X-WOPI-ValidRelativeTarget, which the editor may save under
// instead of telling its person.
type NameTaken struct{ Lock, Valid string }

func (err *NameTaken) Error() string { return "wopi: name taken" }

// InvalidName is a name a file can't be renamed to: answered 400 with Reason
// in X-WOPI-InvalidFileNameError.
type InvalidName struct{ Reason string }

func (err *InvalidName) Error() string { return "wopi: invalid name" }

// Worded is a refusal the drive words as its API words it — a save past what
// the server takes, into a storage that is full, beside a file in a folder
// the person may not add to —: answered with its own status and reason, so
// that an editor tells its person why, not that something failed.
type Worded interface {
	error
	AnswerWOPI(response http.ResponseWriter)
}

// LockMismatch is a lock that doesn't match the file's: Current is the
// file's lock ("" for none), answered in X-WOPI-Lock with 409.
type LockMismatch struct{ Current, Reason string }

func (err *LockMismatch) Error() string { return "wopi: lock mismatch" }

// NewerVersion is a save over a version that is the file's newest no more:
// someone put another there outside the editor — uploaded, or written by an
// agent — while it was open. Current is that version, answered in
// X-Leafen-Newer with 409, which the editor opens, keeping its changes apart.
type NewerVersion struct{ Current string }

func (err *NewerVersion) Error() string { return "wopi: the file has a newer version" }

// Host answers WOPI's file operations on the drive's files.
type Host struct {
	files Files
	mux   *http.ServeMux
	// saves are the saves on their way that letting go of a lock waits for (turns.go).
	saves savesOnTheirWay
}

// New makes the host on the drive.
func New(files Files) *Host {
	host := &Host{files: files, mux: http.NewServeMux()}
	host.mux.HandleFunc(checkFileInfoHTTPMethod+" "+checkFileInfoPath, host.checkFileInfo)
	// The operations X-WOPI-Override names share one route (fileOperation).
	host.mux.HandleFunc(lockHTTPMethod+" "+lockPath, host.fileOperation)
	host.mux.HandleFunc(getFileHTTPMethod+" "+getFilePath, host.getFile)
	host.mux.HandleFunc(putFileHTTPMethod+" "+putFilePath, host.putFile)
	host.mux.HandleFunc(Root, http.NotFound)
	return host
}

// leavingHeader marks an UNLOCK sent by a page of Leafen's own editors as it
// goes (Files.Leave).
const leavingHeader = "X-Leafen-Leaving"

// hostMark is on every answer of the host's, refusals too, in WOPI's own
// header for the server that answered: an editor tells the drive's answer by
// it from one a network or a proxy gives in the drive's place
// (office-web/src/wopi.ts fromDrive). Taking a lock or letting one go answers
// with nothing else, which a network's page at 200 looked the same as.
const hostMark = "X-WOPI-ServerVersion"

// ServeHTTP answers a request under Root.
func (host *Host) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	response.Header().Set(hostMark, "Leafen")
	host.mux.ServeHTTP(response, request)
}

func token(request *http.Request) string {
	if value := request.URL.Query().Get("access_token"); value != "" {
		return value
	}
	return strings.TrimPrefix(request.Header.Get("Authorization"), "Bearer ")
}

// fail answers an error as WOPI has it.
func fail(response http.ResponseWriter, err error) {
	var mismatch *LockMismatch
	var newer *NewerVersion
	var taken *NameTaken
	var worded Worded
	var invalid *InvalidName
	switch {
	case errors.As(err, &invalid):
		response.Header().Set("X-WOPI-InvalidFileNameError", invalid.Reason)
		response.WriteHeader(http.StatusBadRequest)
	case errors.As(err, &taken):
		response.Header().Set("X-WOPI-Lock", taken.Lock)
		if taken.Valid != "" {
			response.Header().Set("X-WOPI-ValidRelativeTarget", EncodeUTF7(taken.Valid))
		}
		response.WriteHeader(http.StatusConflict)
	case errors.As(err, &worded):
		worded.AnswerWOPI(response)
	case errors.As(err, &newer):
		response.Header().Set("X-Leafen-Newer", newer.Current)
		response.WriteHeader(http.StatusConflict)
	case errors.As(err, &mismatch):
		response.Header().Set("X-WOPI-Lock", mismatch.Current)
		if mismatch.Reason != "" {
			response.Header().Set("X-WOPI-LockFailureReason", mismatch.Reason)
		}
		response.WriteHeader(http.StatusConflict)
	case errors.Is(err, ErrToken), errors.Is(err, ErrNotAllowed):
		response.WriteHeader(http.StatusUnauthorized)
	case errors.Is(err, ErrNotFound):
		response.WriteHeader(http.StatusNotFound)
	case errors.Is(err, ErrTooLarge):
		response.WriteHeader(http.StatusRequestEntityTooLarge)
	case errors.Is(err, ErrBase):
		response.WriteHeader(http.StatusPreconditionFailed)
	default:
		// The answer says nothing of why; the server's log does.
		if !errors.Is(err, context.Canceled) {
			log.Printf("drive: an editor's request couldn't be answered: %v", err)
		}
		response.WriteHeader(http.StatusInternalServerError)
	}
}

func writeJSON(response http.ResponseWriter, value any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(response).Encode(value)
}

// checkFileInfo answers CheckFileInfo: what the file is and what the person
// may do with it.
func (host *Host) checkFileInfo(response http.ResponseWriter, request *http.Request) {
	info, err := host.files.CheckFileInfo(request.Context(), token(request), request.PathValue("fileId"))
	if err != nil {
		fail(response, err)
		return
	}
	writeJSON(response, info)
}

// getFile answers GetFile: the file's current content.
func (host *Host) getFile(response http.ResponseWriter, request *http.Request) {
	host.files.GetFile(response, request, token(request), request.PathValue("fileId"))
}

// putFile answers PutFile: new content, saved as a new version under the
// lock the editor holds.
func (host *Host) putFile(response http.ResponseWriter, request *http.Request) {
	if request.Header.Get("X-WOPI-Override") != "PUT" {
		http.Error(response, "unknown operation", http.StatusNotImplemented)
		return
	}
	// A save named is told of only once its token is known to be the file's:
	// whoever has none can't have the drive keep names for them.
	if save := request.Header.Get(saveHeader); save != "" {
		if _, err := host.files.GetLock(request.Context(), token(request), request.PathValue("fileId")); err != nil {
			fail(response, err)
			return
		}
		defer host.saves.begin(request.PathValue("fileId"), save)()
	}
	version, err := host.files.PutFile(request.Context(), token(request), request.PathValue("fileId"),
		request.Header.Get("X-WOPI-Lock"), request.Body, request.ContentLength, request)
	// Collabora Online goes by the time it knew the file by: told of a save
	// over a newer version its way, and of the time each save leaves — one
	// that saves over another's knows no time, and is to know it from then on.
	timed := ofCollabora(request.Header)
	var newer *NewerVersion
	if timed && errors.As(err, &newer) {
		response.Header().Set("Content-Type", "application/json; charset=utf-8")
		response.WriteHeader(http.StatusConflict)
		said, _ := json.Marshal(CoolStatus{COOLStatusCode: 1010})
		_, _ = response.Write(said)
		return
	}
	if err != nil {
		fail(response, err)
		return
	}
	response.Header().Set("X-WOPI-ItemVersion", version)
	if timed {
		if info, err := host.files.CheckFileInfo(request.Context(), token(request), request.PathValue("fileId")); err == nil {
			writeJSON(response, SavedFile{LastModifiedTime: info.LastModifiedTime})
			return
		}
	}
	response.WriteHeader(http.StatusOK)
}

// ofCollabora says whether a request is Collabora Online's, which tells of
// each save in headers of its own.
func ofCollabora(header http.Header) bool {
	for name := range header {
		if strings.HasPrefix(name, "X-Cool-Wopi-") {
			return true
		}
	}
	return false
}

// fileOperation answers the POST operations X-WOPI-Override names.
func (host *Host) fileOperation(response http.ResponseWriter, request *http.Request) {
	ctx, at, id := request.Context(), token(request), request.PathValue("fileId")
	lock := request.Header.Get("X-WOPI-Lock")
	var err error
	switch strings.ToUpper(request.Header.Get("X-WOPI-Override")) {
	case "LOCK":
		err = host.files.Lock(ctx, at, id, lock, request.Header.Get("X-WOPI-OldLock"))
	case "REFRESH_LOCK":
		err = host.files.RefreshLock(ctx, at, id, lock)
	case "UNLOCK":
		// A save named as still on its way is saved first (turns.go), once
		// the token is known to be the file's, the lock kept meanwhile.
		if save := request.Header.Get(afterSaveHeader); save != "" {
			if _, err = host.files.GetLock(ctx, at, id); err == nil {
				host.saves.wait(ctx, id, save, func() { _ = host.files.RefreshLock(ctx, at, id, lock) })
			}
		}
		switch {
		case err != nil:
		case request.Header.Get(leavingHeader) != "":
			err = host.files.Leave(ctx, at, id, lock)
		default:
			err = host.files.Unlock(ctx, at, id, lock)
		}
	case "GET_LOCK":
		var current string
		if current, err = host.files.GetLock(ctx, at, id); err == nil {
			response.Header().Set("X-WOPI-Lock", current)
		}
	case "PUT_RELATIVE":
		suggested := request.Header.Get("X-WOPI-SuggestedTarget")
		relative := request.Header.Get("X-WOPI-RelativeTarget")
		if (suggested == "") == (relative == "") {
			response.WriteHeader(http.StatusNotImplemented)
			return
		}
		name := DecodeUTF7(relative)
		if suggested != "" {
			name = DecodeUTF7(suggested)
		}
		overwrite, _ := strconv.ParseBool(request.Header.Get("X-WOPI-OverwriteRelativeTarget"))
		var answer RelativeFile
		answer, err = host.files.PutRelativeFile(ctx, at, id, name, suggested != "", overwrite, request.Body, request.ContentLength, request)
		if err == nil {
			writeJSON(response, answer)
			return
		}
	case "RENAME_FILE":
		var name string
		if name, err = host.files.RenameFile(ctx, at, id, lock, DecodeUTF7(request.Header.Get("X-WOPI-RequestedName"))); err == nil {
			writeJSON(response, RenamedFile{Name: name})
			return
		}
	case "DELETE":
		err = host.files.DeleteFile(ctx, at, id)
	case "LEAFEN_LET_GO":
		err = host.files.LetGo(ctx, at, id)
	case "LEAFEN_RESTORE_VERSION":
		var version string
		if version, err = host.files.RestoreVersion(ctx, at, id, lock, request.Header.Get("X-Leafen-Version")); err == nil {
			response.Header().Set("X-WOPI-ItemVersion", version)
		}
	default:
		http.Error(response, "unknown operation", http.StatusNotImplemented)
		return
	}
	if err != nil {
		fail(response, err)
		return
	}
	response.WriteHeader(http.StatusOK)
}
