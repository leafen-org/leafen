package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A page's collaboration state as the server stores it: the state vector of
// its stored document, so a device can tell whether the server already has
// its own text edits before it forgets them, as at sign-out; whether a
// device's copy holds anything — text or deletions — the stored document
// does not, so edits the server refused are never let go in silence; and
// what the stored document holds that a device's copy lacks, which a page
// kept for offline use takes while the device is connected.

const (
	collaborationStateVectorPath  = apiRoot + "/collaboration-state/{room}"
	collaborationStateLacksPath   = apiRoot + "/collaboration-state/{room}/lacks"
	collaborationStateMissingPath = apiRoot + "/collaboration-state/{room}/missing"
	// A device's difference from the stored document, sent as Yjs update bytes.
	collaborationLacksMaxBodyBytes = 16 << 20
	// A device copy's state vector, a few bytes for each of its writers.
	collaborationMissingMaxBodyBytes = 64 << 10
)

type collaborationStateLacksResponse struct {
	Lacks bool `json:"lacks"`
}

type collaborationStateVectorResponse struct {
	StateVector string `json:"stateVector"`
}

func registerCollaborationStateVectorRoute(event *core.ServeEvent) {
	event.Router.GET(collaborationStateVectorPath, readCollaborationStateVector)
	event.Router.POST(collaborationStateLacksPath, readCollaborationStateLacks)
	event.Router.POST(collaborationStateMissingPath, readCollaborationStateMissing)
	event.Router.POST(offlinePageMarksPath, readOfflinePageMarks)
	event.Router.POST(closedCopiesPath, readClosedCopies)
}

// collaborationStateRoom is the room of a request from someone who may read
// it; when written, the refusal is already the response and err is its write.
func collaborationStateRoom(request *core.RequestEvent, app core.App) (room string, written bool, err error) {
	user, ok := authenticatedUser(request)
	if !ok {
		return "", true, apiError(request, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	room = strings.TrimSpace(request.Request.PathValue("room"))
	if room == "" || len(room) > maxWorkspacePermissionIdentifierLength {
		return "", true, apiError(request, http.StatusBadRequest, errorCodeInvalidInput, "The page ID is invalid.")
	}
	_, err = authorizeCollaborationStateRoom(app, user.Id, room)
	if isPermissionDenied(err) {
		// One an operation holds a while is told held (page_held_failure_answer.go).
		return "", true, apiError(request, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	}
	return room, false, err
}

// authorizeCollaborationStateRoom says whether the person may read the page,
// or the database page, the room is, with the owner of a page's workspace;
// a database page's is left empty.
func authorizeCollaborationStateRoom(app core.App, userID, room string) (string, error) {
	rowPage, err := isDatabaseRowPageRoom(app, room)
	if err != nil {
		return "", err
	}
	if rowPage {
		_, _, err = authorizeDatabaseRowBodyRoom(app, userID, room)
		if errors.Is(err, errDatabaseRowPageNotFound) {
			err = permissionDenied()
		}
		return "", err
	}
	authorization, err := authorizePage(app, userID, room, permissionWorkspaceRead)
	return authorization.Workspace.OwnerID, err
}

// readCollaborationStateMissing answers what the page's text holds that the
// copy with the posted state vector lacks, as a Yjs update — as its open
// room holds it, else as stored (a room stores what it takes a moment later:
// read as stored, a page opened while someone typed drew their line some 80
// characters short, 2026-11-13), and as its reader may read it, as their
// room's socket sends it: a mention they can't open in marks
// (collaboration_reader_mentions.go). A page opening with no copy whose words
// don't come with its blocks reads them this way beside its room
// (collaboration.ts), and a page kept for offline use takes what it lacks
// (2026-11-13: both read the titles of mentions closed to them, which the
// socket marks). With under=moving it reads them while the page's blocks are on
// their way, as the read of its blocks does (block_move_reading.go): those of a
// page whose words are too many to come with its blocks.
func readCollaborationStateMissing(request *core.RequestEvent) error {
	under := request.Request.URL.Query().Get("under")
	if under != "" && under != "moving" {
		return apiError(request, http.StatusBadRequest, errorCodeInvalidInput,
			refusalMessage("Check the page query.", queryChoiceProblem("under", "moving", under)))
	}
	if under == "moving" {
		// Its body in hand before the snapshot, and answered once that is done: the snapshot's connection waits for no
		// one's network, which a page of many words takes a while to cross.
		sent, err := io.ReadAll(http.MaxBytesReader(request.Response, request.Request.Body, collaborationMissingMaxBodyBytes))
		if err != nil {
			return apiError(request, http.StatusBadRequest, errorCodeInvalidInput, "The state vector is invalid.")
		}
		request.Request.Body = io.NopCloser(bytes.NewReader(sent))
		var answer func() error
		if err := runReadSnapshot(request.Request.Context(), request.App, func(app core.App) error {
			readUnderBlockMove(app)
			answer = readCollaborationStateMissingIn(request, app)
			return nil
		}); err != nil {
			return collaborationStateMissingFailed(request, err)
		}
		return answer()
	}
	return readCollaborationStateMissingIn(request, request.App)()
}

func collaborationStateMissingFailed(request *core.RequestEvent, err error) error {
	return apiErrorWithCause(
		request, http.StatusInternalServerError, errorCodeYgoPersistence,
		"Couldn't read the collaboration state.", "ygo.persistence.state_missing",
		"read", errorCodeYgoPersistence, err,
	)
}

// readCollaborationStateMissingIn reads it in app, and is what answers with it.
func readCollaborationStateMissingIn(request *core.RequestEvent, app core.App) func() error {
	invalid := func() error {
		return apiError(request, http.StatusBadRequest, errorCodeInvalidInput, "The state vector is invalid.")
	}
	room, written, err := collaborationStateRoom(request, app)
	if written {
		return func() error { return err }
	}
	var stateVector crdt.StateVector
	if err == nil {
		request.Request.Body = http.MaxBytesReader(request.Response, request.Request.Body, collaborationMissingMaxBodyBytes)
		encoded, readErr := io.ReadAll(request.Request.Body)
		if readErr != nil {
			return invalid
		}
		if stateVector, readErr = crdt.DecodeStateVectorV1(encoded); readErr != nil {
			return invalid
		}
	}
	var document *crdt.Doc
	if err == nil {
		if document = openPageTextRoom(app, room); document == nil {
			document, _, err = loadYgoDoc(app, room)
		}
	}
	if err != nil {
		return func() error { return collaborationStateMissingFailed(request, err) }
	}
	update := crdt.EncodeStateAsUpdateV1(document, stateVector)
	if user, ok := authenticatedUser(request); ok {
		update = collaborationReaderUpdates(app, user.Id)(document, update)
	}
	return func() error { return request.Blob(http.StatusOK, "application/octet-stream", update) }
}

func readCollaborationStateVector(request *core.RequestEvent) error {
	room, written, err := collaborationStateRoom(request, request.App)
	if written {
		return err
	}
	stateVector := []byte{0}
	if err == nil {
		err = withStoredTextSummary(request.App, room, func(stored *storedTextHeld) error {
			stateVector = encodeYgoStateVector(stored.stateVector())
			return nil
		})
	}
	if err != nil {
		return apiErrorWithCause(
			request, http.StatusInternalServerError, errorCodeYgoPersistence,
			"Couldn't read the collaboration state.", "ygo.persistence.state_vector",
			"read", errorCodeYgoPersistence, err,
		)
	}
	return request.JSON(http.StatusOK, collaborationStateVectorResponse{
		StateVector: base64.StdEncoding.EncodeToString(stateVector),
	})
}

// readCollaborationStateLacks answers whether the stored document would
// change if the posted update were applied to it: new text, or deletions it
// does not have — read from what the stored text holds
// (collaboration_stored_text_summary.go), the update itself not applied.
func readCollaborationStateLacks(request *core.RequestEvent) error {
	room, written, err := collaborationStateRoom(request, request.App)
	if written {
		return err
	}
	var update []byte
	if err == nil {
		request.Request.Body = http.MaxBytesReader(request.Response, request.Request.Body, collaborationLacksMaxBodyBytes)
		update, err = io.ReadAll(request.Request.Body)
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return apiError(request, http.StatusRequestEntityTooLarge, errorCodeInvalidInput, "The update is too large.")
		}
	}
	lacks := false
	if err == nil {
		asked, invalid := textHeldByUpdate(update)
		if invalid != nil || len(update) == 0 {
			return apiError(request, http.StatusBadRequest, errorCodeInvalidInput, "The update is invalid.")
		}
		err = withStoredTextSummary(request.App, room, func(stored *storedTextHeld) error {
			lacks = !stored.holds(asked)
			return nil
		})
	}
	if err != nil {
		return apiErrorWithCause(
			request, http.StatusInternalServerError, errorCodeYgoPersistence,
			"Couldn't read the collaboration state.", "ygo.persistence.state_lacks",
			"read", errorCodeYgoPersistence, err,
		)
	}
	return request.JSON(http.StatusOK, collaborationStateLacksResponse{Lacks: lacks})
}
