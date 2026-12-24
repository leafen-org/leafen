package app

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	accountPasswordStateTable         = "leafen_account_password_state"
	accountPasswordReasonCreated      = "admin_created"
	accountPasswordReasonReset        = "admin_reset"
	accountPasswordStateReadOperation = "account_password_state.read"
)

func registerAccountPasswordStateRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/account/state", readAccountPasswordState)
}

func readAccountPasswordState(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	// Whether the account administers the server comes with its state, so
	// that only an administrator reads the server's settings.
	administrator, err := isAdministrator(event.App, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStateReadFailed,
			"Couldn't load the account security state.", accountPasswordStateReadOperation,
			"storage-read", errorCodeAccountStateReadFailed, err,
		)
	}
	// An organization asking for a password and 2-step verification asks a
	// member's sign-in for what it hasn't gone through (account_two_step_enrolment.go).
	steps, err := currentSignInRuleSteps(event, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStateReadFailed,
			"Couldn't load the account security state.", accountPasswordStateReadOperation,
			"storage-read", errorCodeAccountStateReadFailed, err,
		)
	}
	known, err := accountPasswordKnown(event.App, user.Id)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStateReadFailed,
			"Couldn't load the account security state.", accountPasswordStateReadOperation,
			"storage-read", errorCodeAccountStateReadFailed, err,
		)
	}
	mustChange, err := firstPasswordAsked(event.App, user.Id, currentBrowserSessionID(event), known)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStateReadFailed,
			"Couldn't load the account security state.", accountPasswordStateReadOperation,
			"storage-read", errorCodeAccountStateReadFailed, err,
		)
	}
	wayBack, err := accountWayBack(event.App, user, currentBrowserSessionID(event), known)
	if err != nil {
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeAccountStateReadFailed,
			"Couldn't load the account security state.", accountPasswordStateReadOperation,
			"storage-read", errorCodeAccountStateReadFailed, err,
		)
	}
	return event.JSON(http.StatusOK, accountPasswordStateResponse{
		MustChangePassword: mustChange || steps.Password, Administrator: administrator, PasswordSet: known, WayBack: wayBack,
		TwoStepRequired: steps.TwoStep, TwoStepConfirmRequired: steps.Code,
	})
}

// browserSessionSignInMethod is how a live browser session signed in, or ""
// for none (a key's request).
func browserSessionSignInMethod(app core.App, sessionID string, ownerID string) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	var method string
	err := app.DB().NewQuery(`SELECT [[sign_in_method]] FROM {{leafen_auth_sessions}}
		WHERE [[id]] = {:id} AND [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0`).
		Bind(dbx.Params{"id": sessionID, "ownerId": ownerID}).Row(&method)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return method, err
}

func setMustChangePasswordInTransaction(
	app core.App,
	ownerID string,
	issuedBy string,
	reason string,
) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_account_password_state}} (
			[[owner_id]], [[must_change_password]], [[reason]], [[issued_by]], [[updated_at]]
		) VALUES ({:ownerId}, 1, {:reason}, {:issuedBy}, {:updatedAt})
		ON CONFLICT ([[owner_id]]) DO UPDATE SET
			[[must_change_password]] = 1,
			[[reason]] = excluded.[[reason]],
			[[issued_by]] = excluded.[[issued_by]],
			[[updated_at]] = excluded.[[updated_at]]
	`).Bind(dbx.Params{
		"ownerId": ownerID, "reason": reason, "issuedBy": issuedBy,
		"updatedAt": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}

func clearMustChangePasswordInTransaction(app core.App, ownerID string) error {
	_, err := app.DB().NewQuery(`
		UPDATE {{leafen_account_password_state}}
		SET [[must_change_password]] = 0, [[updated_at]] = {:updatedAt}
		WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{
		"ownerId": ownerID, "updatedAt": time.Now().UTC().UnixMilli(),
	}).Execute()
	return err
}
