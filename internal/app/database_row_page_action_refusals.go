package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// writeDatabaseRowPageActionError answers a change of a database item that
// was refused or failed at stage.
func writeDatabaseRowPageActionError(event *core.RequestEvent, err error, stage string) error {
	if answered, err := answerDecisionHeld(event, err); answered {
		return err
	}
	if words := deletionForGoodRefusal("page", err); words != "" {
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, words)
	}
	var requestError *graphRequestError
	switch {
	case errors.Is(err, errDatabaseRowPageReadOnly):
		return apiError(event, http.StatusForbidden, errorCodePermissionDenied, "You can view this database row but not change it.")
	case errors.Is(err, errDatabaseRowPageMoveDenied):
		return apiError(event, http.StatusForbidden, errorCodeDatabaseRowPageMoveDenied,
			"Moving it out of its database, or into another, needs full access to it and edit access to where it goes.")
	case errors.Is(err, errDatabaseRowPageNotFound), errors.Is(err, errDatabaseMutationNotFound), isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeDatabaseRowPageNotFound, "Database row not found.")
	case errors.Is(err, errLegalHoldPreventsPermanentDelete):
		return apiError(event, http.StatusPreconditionFailed, errorCodeLegalHoldPreventsPermanentDelete, "Release the active legal hold, then permanently delete.")
	case databaseRowTrashRefused(err):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageInTrash, "A row in Trash can be changed after it's restored.")
	case errors.Is(err, errDatabaseRowPageMoveDropsValues):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageMoveDropsValues, "The property values lost by the move changed. Check them again.")
	case errors.Is(err, errDatabaseRowPageValueChanged):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageValueChanged, "The value changed since it was read.")
	case errors.Is(err, errDatabaseRowPageNotTrashed):
		// As a page's permanent deletion says it (page_permanent_delete_route.go).
		return apiError(event, http.StatusConflict, errorCodePagePermanentDeleteNotTrashed, "Move the page to Trash first.")
	case errors.Is(err, errDatabaseRowPageNotInTrash):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageConflict, "The database row isn't in Trash.")
	case errors.Is(err, errDatabaseRowPageConflict), errors.Is(err, errDatabaseMutationConflict),
		errors.Is(err, errDatabaseMutationRequestIDReused):
		return apiError(event, http.StatusConflict, errorCodeDatabaseRowPageConflict, "The database row changed. Try again.")
	case errors.As(err, &requestError):
		apiErrorBecause(event, "", pageHeldRefusal(err))
		return apiError(event, requestError.status, requestError.code, requestError.message)
	default:
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeDatabaseRowPageFailed,
			"Couldn't complete the database row operation.", "database_row_page", stage,
			errorCodeDatabaseRowPageFailed, err,
		)
	}
}
