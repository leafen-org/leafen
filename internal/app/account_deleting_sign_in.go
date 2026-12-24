package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account being deleted — by its person or by an administrator, its
// workspaces and files still being taken away — is gone to every way in: a
// sign-in to it answers as one to an account that isn't there, as it does
// once the deletion ends. It never says an administrator deactivated it:
// that named a way back there isn't ("ask an administrator") and told anyone
// trying the address that it has an account. Each way in answers in its own
// words for an account it doesn't know: a password's no match
// (accountBeingDeletedFailure), a passkey's start again, a device code's
// code the server didn't give, a confirmation link's expired link, a sign-in
// provider's or a company's single sign-on's completion that is no good any
// more, and the 2-step code's login that ended.
var errAccountBeingDeleted = errors.New(errorCodeInvalidCredentials)

// accountBeingDeletedFailure is a password sign-in's answer for an address
// with no account.
var accountBeingDeletedFailure = apiFailureSpec{
	Status: http.StatusUnauthorized, Code: errorCodeInvalidCredentials,
	Message: "The email or password is incorrect.",
	Stage:   "account-state", CauseCode: errorCodeInvalidCredentials,
}

// refuseAccountBeingDeleted is errAccountBeingDeleted for an account being
// deleted or deleted.
func refuseAccountBeingDeleted(app core.App, userID string) error {
	state, err := loadAdministratorAccountState(app, userID)
	if err != nil {
		return err
	}
	if state.Status == administratorAccountStatusDeleting || state.Status == administratorAccountStatusDeleted {
		return errAccountBeingDeleted
	}
	return nil
}

// authorizeSignInBeforeChallenge is what a sign-in checks before it asks an
// account's 2-step code: the account is not being deleted (whose code step
// would say it is there) and its organization takes the way it signed in,
// through provider when it was one's login.
func authorizeSignInBeforeChallenge(app core.App, userID, method, provider string) error {
	if err := refuseAccountBeingDeleted(app, userID); err != nil {
		return err
	}
	return authorizeEnterpriseSSOSignIn(app, userID, method, provider)
}
