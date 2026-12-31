package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account's first link — the one-time link an administrator hands the
// person of an account they made or reset, whose password nobody knows yet
// (administrator_account_links.go) — signs that person in even where their
// organization asks for a password and 2-step verification rather than a
// registered device: it is the only way in such an account has, made before
// or after the person joined the organization. The sign-in it opens is no
// registered device (authSessionMethodAccountLink), and it reaches nothing
// but the account's own first steps — choosing its password and, where the
// organization asks, turning on 2-step verification — until both are done:
// no workspace, page, key, agent connection or app sign-in. Then it is a
// sign-in as any other. Every other device code of such a member is refused
// as before, and a link used once, or past its week, opens nothing.
//
// The sign-in an invitation makes an account with is such a first one where
// the organization it brings the person into asks so (auth_invitation_join.go):
// refused as a registered device, the person invited had no way in at all
// (2026-12-23). So is one that goes on from an earlier one of the account's,
// at the server's new address (address_handoff.go).

const authSessionMethodAccountLink = "account-link"

// deviceCodeSignInMethod is how a device code signs its account in: as a
// registered device, or — an administrator's week-long first link of an
// account whose password nobody knows, which its organization refuses as a
// device — as the account's first link.
func deviceCodeSignInMethod(app core.App, ownerID, issuedBy string, lifetime int64) (string, error) {
	if issuedBy == "" || issuedBy == ownerID || lifetime <= deviceCodeLifetime.Milliseconds() {
		return authSessionMethodDevice, nil
	}
	known, err := accountPasswordKnown(app, ownerID)
	if err != nil || known {
		return authSessionMethodDevice, err
	}
	return deviceOrFirstSignInMethod(app, ownerID)
}

// deviceOrFirstSignInMethod is how a sign-in no code of a device's asks for
// is made — the account's own first one, or one that goes on from another of
// its sign-ins: as a registered device, or, where the person's organization
// asks for a password and 2-step verification rather than one, as the
// account's first link, held to what it still owes that rule (signInHeld).
func deviceOrFirstSignInMethod(app core.App, ownerID string) (string, error) {
	err := authorizeDeviceSignIn(app, ownerID)
	if errors.Is(err, errDeviceSignInRestricted) {
		return authSessionMethodAccountLink, nil
	}
	// Refused for another reason, the sign-in itself says so.
	if errors.Is(err, errSAMLRequired) {
		err = nil
	}
	return authSessionMethodDevice, err
}

// signInHeld says whether a sign-in reaches only its first steps: the
// account's first link until its password is chosen, and any sign-in its
// organization's login rule still holds (account_two_step_enrolment.go).
func signInHeld(app core.App, method, sessionID, userID string) (bool, error) {
	if method == authSessionMethodAccountLink {
		if known, err := accountPasswordKnown(app, userID); err != nil || !known {
			return true, err
		}
	}
	steps, err := organizationSignInRuleSteps(app, method, sessionID, userID)
	return steps.held(), err
}

// accountLinkFirstStep is what a held sign-in may call: reading its own
// account and the first run's steps, choosing its password, turning on 2-step
// verification or confirming this sign-in with its code, its language, going
// on to the server's new address, as held there as here, and signing out.
func accountLinkFirstStep(method, path string) bool {
	route := strings.TrimPrefix(path, apiRoot)
	switch method {
	case http.MethodGet:
		return strings.HasPrefix(route, "/account/") || route == "/first-run"
	case http.MethodPost:
		return route == "/account/password" || route == "/account/mfa/totp/enroll" || route == "/account/mfa/totp/confirm" ||
			route == "/account/sessions/current/second-factor" ||
			route == addressHandoffIssuePath || route == addressHandoffAppsPath ||
			// What choosing the password may ask first (password_set_check.go).
			route == "/account/reauth/passkey" || route == "/account/reauth/sso" || route == "/account/reauth/mail"
	case http.MethodPut:
		return route == "/account/language"
	case http.MethodDelete:
		return strings.HasPrefix(route, "/account/sessions/")
	}
	return false
}

// refuseHeldSignInCall answers a held sign-in's call outside its first steps
// (true), or lets it go on.
func refuseHeldSignInCall(event *core.RequestEvent, method, sessionID string) (bool, error) {
	if !signInRuleMethod(method) || accountLinkFirstStep(event.Request.Method, event.Request.URL.Path) {
		return false, nil
	}
	held, err := signInHeld(event.App, method, sessionID, event.Auth.Id)
	if err != nil {
		return true, apiErrorWithCause(
			event, http.StatusServiceUnavailable, errorCodeAuthSessionUnavailable,
			"Couldn't check the login state.", diagnosticOperation(event),
			"session-first-steps", "SESSION_AUTHORITY_READ_FAILED", err,
		)
	}
	if !held {
		return false, nil
	}
	return true, apiError(event, http.StatusForbidden, errorCodeAccountFirstStepsRequired,
		"This login opens nothing until its first steps are done: the account's password chosen and, where its organization asks for a password and 2-step verification, 2-step verification on and this login confirmed with its code.")
}
