package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A data source's move — or its undoing — the app asks under a request ID is
// answered, sent again under that ID, as the move it took, before anything
// else of the request is looked at: moved to another page, the source is no
// longer on the page the request names, moved back it is no longer where the
// undoing takes it from, and while it moves its pages are held by the move
// itself. The move sent again is one whose answer never came — its
// connection gone, or given up on past the wait the app gives a write — and
// asked anew it was refused as not found or changed, or made a second
// database. The request makes the same new view and new database each time
// (their IDs come from it), its job keeps the request (a move to another
// page) or its page's change does (a move within the page), and only the
// same request is answered so; another under that ID is refused.

const dataSourceMoveRequestIDBytes = 128

// dataSourceMoveAsk is a move asked under a request ID: Key its job's request
// ID, MutationID its page's change's, Hash what was asked, and the IDs its new
// table view and new database take.
type dataSourceMoveAsk struct {
	Key, MutationID, Hash, ViewID, DatabaseID string
}

// dataSourceMoveAsked is the ask of a move ("data-source-move") or its
// undoing ("data-source-move-back") on a page's source, the request's own
// fields in `asked`; none without a request ID.
func dataSourceMoveAsked(kind, actorID, pageID, dataSourceID, requestID string, asked ...string) dataSourceMoveAsk {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return dataSourceMoveAsk{}
	}
	digest := sha256.Sum256([]byte(strings.Join(append([]string{kind, actorID, pageID, dataSourceID, requestID}, asked...), "\x00")))
	return dataSourceMoveAsk{
		Key: kind + ":" + requestID, MutationID: "database-" + kind + ":" + requestID,
		Hash:       hex.EncodeToString(digest[:]),
		ViewID:     derivedDatabaseEntityID(kind+"-view", actorID, dataSourceID, requestID),
		DatabaseID: derivedDatabaseEntityID(kind+"-database", actorID, dataSourceID, requestID),
	}
}

// answerDataSourceMoveTakenBefore answers a move sent again as the move
// taken, if it is one: whether it answered, and how. viewID is the view the
// move made that its answer names, if any; failed what a failed move says.
func answerDataSourceMoveTakenBefore(
	event *core.RequestEvent, actorID, requestID string, ask dataSourceMoveAsk, viewID, failed string,
) (bool, error) {
	if ask.Key == "" {
		return false, nil
	}
	if len(strings.TrimSpace(requestID)) > dataSourceMoveRequestIDBytes {
		return true, apiError(event, http.StatusBadRequest, errorCodeDatabaseDataSourceInvalid,
			"requestId is a new id of yours, 1–128 bytes, so the same move sent again isn't made twice.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	dataSourceID := strings.TrimSpace(event.Request.PathValue("dataSourceId"))
	response, taken, err := dataSourceMoveTakenBefore(event.App, actorID, pageID, dataSourceID, ask, viewID)
	switch {
	case errors.Is(err, errDataSourceMoveRequestReused):
		return true, apiError(event, http.StatusConflict, errorCodeDatabaseDataSourceConflict,
			"This requestId was used for another move. Send a new one.")
	case err != nil:
		return true, databaseDataSourceError(event, err, "taken-before")
	case !taken:
		return false, nil
	case response.Status == blockMovePhaseFailed:
		return true, apiError(event, http.StatusConflict, errorCodeDatabaseDataSourceConflict, failed)
	case response.Status == "moving":
		return true, event.JSON(http.StatusAccepted, response)
	}
	return true, event.JSON(http.StatusOK, response)
}

var errDataSourceMoveRequestReused = errors.New("data source move request ID reused")

// dataSourceMoveTakenBefore finds the move a request took: its job, for a
// move to another page, or its page's change, for one within the page.
func dataSourceMoveTakenBefore(
	app core.App, actorID, pageID, dataSourceID string, ask dataSourceMoveAsk, viewID string,
) (databaseDataSourceResponse, bool, error) {
	jobID, found, err := dataSourceMoveJobTaken(app, actorID, ask)
	if err != nil {
		return databaseDataSourceResponse{}, false, err
	}
	if found {
		return dataSourceMoveJobAnswer(app, actorID, dataSourceID, jobID)
	}
	// Within the page, its change took the source to its database.
	response := databaseDataSourceResponse{DataSourceID: dataSourceID}
	page, err := authorizePageBody(app, actorID, pageID, permissionWorkspaceWrite)
	if err != nil {
		return response, false, refusedUnlessStorage(nil, err)
	}
	hash, changed, err := storedGraphMutationRequestHash(app, page.Workspace.OwnerID, pageID, ask.MutationID)
	if err != nil || !changed {
		return response, false, err
	}
	if hash != ask.Hash {
		return response, false, errDataSourceMoveRequestReused
	}
	identity := notionOAuthBearerIdentity{PrincipalID: actorID, WorkspaceID: page.Workspace.WorkspaceID}
	current, err := authorizeNotionDataSourceParentCurrent(app, identity, dataSourceID, permissionWorkspaceWrite)
	if err != nil {
		return response, false, refusedUnlessStorage(errDatabaseRowPageNotFound, err)
	}
	response.Status, response.DatabaseID, response.ViewID = "moved", current.Container.ContainerID, viewID
	return response, true, nil
}

// dataSourceMoveJobAnswer answers as the move to another page its job holds
// goes: moved, still moving (followed by its job), or failed.
func dataSourceMoveJobAnswer(app core.App, actorID, dataSourceID, jobID string) (databaseDataSourceResponse, bool, error) {
	response := databaseDataSourceResponse{DataSourceID: dataSourceID}
	job, err := loadBlockMoveJobByID(app, jobID, actorID)
	if err != nil {
		return response, false, refusedUnlessStorage(errDatabaseRowPageNotFound, err)
	}
	payload, _, err := loadDataSourceMovePayload(app, jobID)
	if err != nil || payload.DataSourceID != dataSourceID {
		return response, false, refusedUnlessStorage(errDataSourceMoveRequestReused, err)
	}
	if err := authorizeBlockMoveActor(app, job); err != nil {
		return response, false, refusedUnlessStorage(errDatabaseRowPageNotFound, err)
	}
	response.DatabaseID = job.TargetRootBlockID
	if !payload.MoveViews {
		response.ViewID = payload.ViewID
	}
	switch job.Phase {
	case blockMovePhaseCompleted:
		response.Status = "moved"
	case blockMovePhaseFailed:
		response.Status = blockMovePhaseFailed
	default:
		response.Status, response.JobID = "moving", jobID
	}
	return response, true, nil
}

// dataSourceMoveJobTaken is the job a move to another page asked under the
// request holds, if one does: its ID, refused when its request was another.
func dataSourceMoveJobTaken(app core.App, actorID string, ask dataSourceMoveAsk) (string, bool, error) {
	if ask.Key == "" {
		return "", false, nil
	}
	stored, err := loadStoredJobByRequest(app, actorID, ask.Key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	payload, isMove, err := loadDataSourceMovePayload(app, stored.ID)
	if err != nil {
		return "", false, err
	}
	if stored.Kind != blockMoveJobKind || !isMove || payload.Asked != ask.Hash {
		return "", false, errDataSourceMoveRequestReused
	}
	return stored.ID, true, nil
}

// dataSourceMoveJobSpec is where the move a job holds goes, as its start
// answers it.
func dataSourceMoveJobSpec(app core.App, jobID string) (string, dataSourceMoveSpec, error) {
	job, err := loadBlockMoveJobByID(app, jobID, "")
	if err != nil {
		return "", dataSourceMoveSpec{}, err
	}
	payload, _, err := loadDataSourceMovePayload(app, jobID)
	return jobID, payload.spec(job.TargetRootBlockID), err
}
