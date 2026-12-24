package app

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var (
	errBlockMoveInvalid         = &blockMoveFailure{code: errorCodeBlockMoveInvalid}
	errBlockMoveNotFound        = &blockMoveFailure{code: errorCodeBlockMoveNotFound}
	errBlockMoveRequestIDReused = &blockMoveFailure{code: errorCodeBlockMoveRequestIDReused}
	errBlockMoveConflict        = &blockMoveFailure{code: errorCodeBlockMoveConflict}
	// A move to another page without the full access to the page it leaves (refuseBlockLeavingPage).
	errBlockMoveNeedsFullAccess = &blockMoveFailure{code: errorCodePermissionDenied}
	// Blocks sent to a page the person can read but not edit (refuseBlocksToReadOnlyPage).
	errBlockMoveToReadOnlyPage = &blockMoveFailure{code: errorCodeDestinationReadOnly}
)

type blockMoveFailure struct {
	code string
}

func (failure *blockMoveFailure) Error() string {
	return failure.code
}

func startBlockMove(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	sourcePageID := strings.TrimSpace(event.Request.PathValue("sourcePageId"))
	blockID := strings.TrimSpace(event.Request.PathValue("blockId"))
	input := blockMoveInput{}
	if event.Request.ContentLength > blockMoveMaxBodyBytes {
		return blockMoveError(event, blockMoveRefused("the body is over %s: send it in parts", requestByteSize(blockMoveMaxBodyBytes)), "bind")
	}
	if err := event.BindBody(&input); err != nil {
		return blockMoveError(event, bodyRefusal(errBlockMoveInvalid, "block move", err), "bind")
	}
	input.RequestID = strings.TrimSpace(input.RequestID)
	// A move too large for one request is the request its parts make (block_move_parts.go).
	if input.Parts != 0 {
		// Named alone again after its answer never came, one the server took answers as taken, its parts let go
		// of then (block_move_taken_before.go).
		if answered, err := answerBlockMoveTakenBefore(event, user.Id, sourcePageID, blockID, input); answered {
			return err
		}
		defer forgetBlockMoveParts(event.App, user.Id, input.RequestID)
		whole, err := blockMoveInputOfParts(event.App, user.Id, sourcePageID, blockID, input)
		if err != nil {
			return blockMoveError(event, err, "parts")
		}
		input = whole
	}
	// The body's pages and blocks are taken by the IDs an address names, a
	// UUID without its dashes as with them, as the path's are
	// (native_api_id_aliases.go): an agent copying a block an <unknown> line
	// names gives them so (notionMarkdownUnknownCopyWay).
	input.DestinationPageID = nativeIDWithDashes(strings.TrimSpace(input.DestinationPageID))
	input.Operation = strings.TrimSpace(input.Operation)
	input.PlaceAfter = nativeIDWithDashes(strings.TrimSpace(input.PlaceAfter))
	input.PlaceParent = nativeIDWithDashes(strings.TrimSpace(input.PlaceParent))
	if !normalizeBlockMoveFollowing(&input) {
		return blockMoveError(event, blockMoveRefused("%s", blockMoveFollowingProblem(sourcePageID, blockID, input)), "validate")
	}
	if sourcePageID == "" || blockID == "" || input.RequestID == "" ||
		input.DestinationPageID == "" ||
		len([]rune(input.RequestID)) > maxBlockMoveRequestIDRunes ||
		len(sourcePageID) > maxWorkspacePermissionIdentifierLength ||
		len(input.DestinationPageID) > maxWorkspacePermissionIdentifierLength ||
		len(blockID) > maxGraphBlockIdentifierLength ||
		len(input.PlaceAfter) > maxGraphBlockIdentifierLength || len(input.PlaceParent) > maxGraphBlockIdentifierLength {
		return blockMoveError(event, blockMoveRefused("%s", blockMoveRequestProblem(sourcePageID, blockID, input)), "validate")
	}
	// Sent again after its answer never came, a move the server took answers as taken (block_move_taken_before.go).
	if answered, err := answerBlockMoveTakenBefore(event, user.Id, sourcePageID, blockID, input); answered {
		return err
	}
	// A page it goes to that the person can't open is not found as that
	// page, named as sent, before anything of the move is read; the block's
	// own denial is its block not found, never the job's.
	if err := destinationPageUnseen(event.App, user.Id, input.DestinationPageID, "destinationPageId"); err != nil {
		return blockMoveError(event, err, "destination")
	}
	// Into a database's rows, a block goes as a page moved into it does (block_move_rows.go).
	leaving := append([]string{blockID}, input.FollowingBlockIDs...)[:blockMoveLeavingChecks(input)]
	if err := refuseBlocksLeavingPage(event.App, user.Id, leaving, sourcePageID, input.DestinationPageID, input.Operation); err != nil {
		return blockMoveError(event, err, "full-access")
	}
	if err := refuseBlocksToReadOnlyPage(event.App, user.Id, input.DestinationPageID); err != nil {
		return blockMoveError(event, err, "destination")
	}
	// An agent's move whose sub-pages it opens to more people asks its person (agent_page_opening_ask.go).
	if asked, err := askBeforeOpening(event, func() (pageOpening, error) {
		return blockMoveOpening(event.App, sourcePageID, input.DestinationPageID, input.Operation, append([]string{blockID}, input.FollowingBlockIDs...))
	}); asked {
		return err
	}
	admission, err := admitBlockMoveOrRowsBack(event.App, user.Id, sourcePageID, blockID, input)
	if errors.Is(err, errBlockMoveNotFound) || isPermissionDenied(err) && !refusedWithReason(err) && pageAccessHeld(err) == "" {
		err = blockMoveBlocksUnseen(sourcePageID, blockID, input)
	}
	if err != nil {
		return blockMoveError(event, err, "admit")
	}
	response, err := blockMoveResponseForJob(event.App, admission.Job, admission.Duplicate)
	if err != nil {
		return blockMoveError(event, err, "response")
	}
	if runner, ok := event.App.Store().Get(durableJobRunnerStoreKey).(*durableJobRunner); ok {
		runner.notify()
	}
	status := blockMoveStartStatus(response)
	return event.JSON(status, response)
}

// blockMoveStartStatus is a start's answer: accepted while the move runs, OK once it has ended.
func blockMoveStartStatus(response blockMoveResponse) int {
	if response.Status == blockMoveStatusCompleted || response.Status == blockMoveStatusFailed {
		return http.StatusOK
	}
	return http.StatusAccepted
}

// blockMoveBlocksUnseen is a move's or copy's refusal of a block it takes
// that isn't on its page, or isn't one the person can open: not found as
// that block, the path naming it, never as a job of moving blocks, which
// only a read of one is.
func blockMoveBlocksUnseen(sourcePageID, blockID string, input blockMoveInput) error {
	message := "Check blockId: no block you can open has the ID " + blockID + " on page " + sourcePageID + "."
	if len(input.FollowingBlockIDs) > 0 {
		message = "Check blockId and followingBlockIds: one of these blocks isn't on page " + sourcePageID + ", or isn't one you can open."
	}
	return refusedForMissing(http.StatusNotFound, errorCodeBlockMoveNotFound, message, apiErrorTarget{Kind: "block", ID: blockID})
}

func readBlockMove(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	jobID := strings.TrimSpace(event.Request.PathValue("jobId"))
	if jobID == "" {
		return blockMoveError(event, blockMoveRefused("the job ID in the path is empty"), "validate-read")
	}
	job, err := loadBlockMoveJobByID(event.App, jobID, user.Id)
	if errors.Is(err, sql.ErrNoRows) {
		return blockMoveError(event, errBlockMoveNotFound, "read")
	}
	if err != nil {
		return blockMoveError(event, err, "read")
	}
	// Read back while its maker may carry it on, a guest by its pages (authorizeBlockMoveActor).
	if err := authorizeBlockMoveActor(event.App, job); err != nil {
		return blockMoveError(event, refusedUnlessStorage(errBlockMoveNotFound, err), "authorize-read")
	}
	response, err := blockMoveResponseForJob(event.App, job, false)
	if err != nil {
		return blockMoveError(event, err, "response-read")
	}
	return event.JSON(http.StatusOK, response)
}

func blockMoveError(event *core.RequestEvent, err error, stage string) error {
	if storageError, ok := persistentWriteStorageAPIError(
		event, err, persistentWriteBlockMove, stage,
	); ok {
		return storageError
	}
	// A held page a refusal names is named, with what holds it, as a content change's is (writeGraphError).
	if held, answer := answerNamedPageHeld(event, err); held {
		return answer
	}
	status, code, message, refused := blockMoveRefusal(err)
	// Blocks refused by the database they go into as its rows say why, as a page moved into it does (block_move_rows.go).
	requestError := &graphRequestError{}
	switch {
	case refused:
	case errors.As(err, &requestError):
		status, code, message = requestError.status, requestError.code, requestError.message
	case refusedWithReason(err):
		status, code, message = refusalAnswer(event, status, code, message, err)
	case isPermissionDenied(err):
		status, code, message = http.StatusNotFound,
			errorCodeBlockMoveNotFound, "Block move or copy job not found."
	default:
		status, code, message = http.StatusServiceUnavailable,
			errorCodeBlockMoveUnavailable, "Couldn't move or copy the blocks."
	}
	reference := newDiagnosticReference()
	return writeAPIErrorWithReference(
		event, status, code, message, reference, "block_move", stage,
		code, err, diagnosticSourcePosition(1),
	)
}

// blockMoveRefusal is how a block move's or copy's refusal answers,
// wherever it is refused: on its own routes, and in a content change that
// starts one, as a page's block whose body moves into the page or back
// (writeGraphError; 2026-11-16: a refused return of a page's body to its
// block answered a content change with a 500).
func blockMoveRefusal(err error) (status int, code, message string, refused bool) {
	switch {
	case errors.Is(err, errBlockMoveInvalid):
		return http.StatusBadRequest, errorCodeBlockMoveInvalid, refusalMessage("Check the block move or copy request.", refusalReason(err)), true
	case errors.Is(err, errBlockMoveNotFound):
		return http.StatusNotFound, errorCodeBlockMoveNotFound, "Block move or copy job not found.", true
	case errors.Is(err, errBlockMoveRequestIDReused):
		return http.StatusConflict, errorCodeBlockMoveRequestIDReused, "This request ID was used for a different block operation.", true
	case errors.Is(err, errBlockMoveConflict):
		return http.StatusConflict, errorCodeBlockMoveConflict, "Blocks can't be moved or copied between these pages.", true
	case errors.Is(err, errBlockMovePartsMissing):
		return http.StatusConflict, errorCodeBlockMovePartsMissing, "Some of this move's parts are not here: send its parts again, then the move.", true
	case errors.Is(err, errBlockMoveNeedsFullAccess):
		return http.StatusForbidden, errorCodePermissionDenied, "Moving blocks to another page takes full access to the page they leave.", true
	case errors.Is(err, errBlockMoveToReadOnlyPage):
		return http.StatusForbidden, errorCodeDestinationReadOnly, "Check destinationPageId: " + destinationReadOnlyWords("that page") + ".", true
	}
	return 0, "", "", false
}
