package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func requestEmailVerification(event *core.RequestEvent) error {
	return askAuthMail(event, authMessageVerification, errorCodeEmailVerificationFailed,
		"Couldn't send the verification email.", "Couldn't request email verification.")
}

func confirmEmailVerification(event *core.RequestEvent) error {
	input := authTokenInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAuthTokenInvalid, "The verification link is invalid.")
	}
	if strings.TrimSpace(input.Token) == "" {
		return refuseMissingInput(event, errorCodeAuthTokenInvalid, "token", "the token at the end of the verification link.")
	}
	response := sessionResponse{}
	var err error
	_, err = consumeAuthMessage(event.App, strings.TrimSpace(input.Token), authMessageVerification, func(txApp core.App, user *core.Record) error {
		user.SetVerified(true)
		if err := txApp.Save(user); err != nil {
			return err
		}
		// Confirming the address proves it (account_email_proof.go).
		if err := markAccountEmailProven(txApp, user.Email()); err != nil {
			return err
		}
		if err := admitVerifiedEmailInvitations(txApp, user); err != nil {
			return err
		}
		response, err = issueAuthenticatedBrowserSessionInTransaction(
			txApp, user, browserSessionMetadataFromEvent(event), false,
			samlAuthenticationMethodPassword, "", "",
		)
		return err
	})
	if errors.Is(err, errAuthMessageConsumed) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenConsumed, "This verification link was already used.")
	}
	if errors.Is(err, errAuthMessageInvalid) || errors.Is(err, errAccountBeingDeleted) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenInvalid, "The verification link expired or is invalid.")
	}
	if errors.Is(err, errSAMLRequired) || errors.Is(err, errAuthSessionCapacity) || errors.Is(err, errAdministratorAccountDisabled) {
		return browserSessionAPIError(event, err)
	}
	if err != nil {
		if storageError, ok := authStorageAPIError(
			event, err, "auth.email_verification", "storage-write",
		); ok {
			return storageError
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeEmailVerificationFailed, "Couldn't verify the email.", err)
	}
	return event.JSON(http.StatusOK, response)
}

func requestPasswordReset(event *core.RequestEvent) error {
	return askAuthMail(event, authMessagePasswordReset, errorCodePasswordResetFailed,
		"Couldn't send the reset email.", "Couldn't request a password reset.")
}

func confirmPasswordReset(event *core.RequestEvent) error {
	input := passwordResetConfirmInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the new password.", bodyRefusalReason("password reset", err)))
	}
	if strings.TrimSpace(input.Token) == "" {
		return refuseMissingInput(event, errorCodeInvalidInput, "token", "the token at the end of the reset link.")
	}
	if input.Password == "" {
		return refuseMissingInput(event, errorCodeInvalidInput, "password", "the new password, and passwordConfirm the same.")
	}
	if !authPasswordAcceptable(input.Password) || input.Password != input.PasswordConfirm {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the new password.", newPasswordProblem("password", "passwordConfirm")))
	}
	// Hashed before the transaction (password_outside_transaction.go).
	password := preparePassword(event.App, "users", input.Password)
	resetUser, err := consumeAuthMessage(event.App, strings.TrimSpace(input.Token), authMessagePasswordReset, func(txApp core.App, user *core.Record) error {
		password.set(user)
		if err := txApp.Save(user); err != nil {
			return err
		}
		if err := markAccountPasswordKnown(txApp, user.Id); err != nil {
			return err
		}
		// The person chose it: an administrator's earlier ask for a new one is answered.
		if err := clearMustChangePasswordInTransaction(txApp, user.Id); err != nil {
			return err
		}
		// The new password renews the account's token key, which ends every
		// sign-in; their sessions end too, so the devices list shows none of
		// them (2026-10-25: a reset left them listed, with "로그아웃").
		return revokeAllBrowserSessions(txApp, user.Id)
	})
	if errors.Is(err, errAuthMessageConsumed) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenConsumed, "This reset link was already used.")
	}
	if errors.Is(err, errAuthMessageInvalid) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenInvalid, "The reset link expired or is invalid.")
	}
	if err != nil {
		if storageError, ok := authStorageAPIError(
			event, err, "auth.password_reset", "storage-write",
		); ok {
			return storageError
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePasswordResetFailed, "Couldn't reset the password.", err)
	}
	// Which account it was: a tab signed in to it knows its sign-in just
	// ended and offers to sign in again (2026-10-26: it offered the workspace).
	// The link's holder already has the address it was sent to.
	result := passwordResetConfirmResponse{}
	if resetUser != nil {
		noticeAccountSecurityChange(event, resetUser.Id, securityChangePasswordReset, "")
		result = passwordResetConfirmResponse{UserID: resetUser.Id, Email: resetUser.Email()}
	}
	return event.JSON(http.StatusOK, result)
}

// checkPasswordReset says whether a reset link can still be used, without
// using it, so the reset page says so as it opens (2026-10-16: a used link
// was refused only after both password fields were typed).
func checkPasswordReset(event *core.RequestEvent) error {
	input := struct {
		Token string `json:"token"`
	}{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the reset link.", bodyRefusalReason("reset link", err)))
	}
	if strings.TrimSpace(input.Token) == "" {
		return refuseMissingInput(event, errorCodeInvalidInput, "token", "the token at the end of the reset link.")
	}
	err := checkAuthMessage(event.App, strings.TrimSpace(input.Token), authMessagePasswordReset)
	if errors.Is(err, errAuthMessageConsumed) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenConsumed, "This reset link was already used.")
	}
	if errors.Is(err, errAuthMessageInvalid) {
		return apiError(event, http.StatusConflict, errorCodeAuthTokenInvalid, "The reset link expired or is invalid.")
	}
	if err != nil {
		if storageError, ok := authStorageAPIError(event, err, "auth.password_reset", "storage-read"); ok {
			return storageError
		}
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodePasswordResetFailed, "Couldn't check the reset link.", err)
	}
	return event.NoContent(http.StatusNoContent)
}

func bindAuthEmail(event *core.RequestEvent) (authEmailInput, bool) {
	input := authEmailInput{}
	if err := event.BindBody(&input); err != nil {
		_ = apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the email.", bodyRefusalReason("address", err)))
		return input, false
	}
	email, emailOK := normalizeEmailIdentity(input.Email)
	input.Email = email
	if !emailOK {
		_ = apiError(event, http.StatusBadRequest, errorCodeInvalidInput, refusalMessage("Check the email.", accountEmailProblem))
		return input, false
	}
	return input, true
}

func authEmailDeliveryAPIError(event *core.RequestEvent, message string, cause error) error {
	if storageError, ok := authStorageAPIError(
		event, cause, diagnosticOperation(event), "auth-message-storage",
	); ok {
		return storageError
	}
	return apiErrorWithCause(
		event, http.StatusServiceUnavailable, errorCodeEmailDeliveryFailed, message,
		diagnosticOperation(event), "auth-message-delivery", errorCodeEmailDeliveryFailed, cause,
	)
}

type errorCode string

func (code errorCode) Error() string { return string(code) }
