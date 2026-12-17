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

const authSessionMethodAccountLink = "account-link"

// deviceCodeSignInMethod is how a device code signs its account in: as a
// registered device, or — an administrator's week-long first link of an
// account whose password nobody knows, which its organization refuses as a
// device — as the account's first link.
func deviceCodeSignInMethod(app core.App, ownerID, issuedBy string, lifetime int64) (string, error) {
	if issuedBy == "" || issuedBy == ownerID || lifetime <= deviceCodeLifetime.Milliseconds() {
		return authSessionMethodDevice, nil
	}
	if err := authorizeDeviceSignIn(app, ownerID); !errors.Is(err, errDeviceSignInRestricted) {
		// Allowed as a device, or refused for another reason the sign-in says.
		return authSessionMethodDevice, nil
	}
	known, err := accountPasswordKnown(app, ownerID)
	if err != nil || known {
		return authSessionMethodDevice, err
	}
	return authSessionMethodAccountLink, nil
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
// verification or confirming this sign-in with its code, its language, and
// signing out.
func accountLinkFirstStep(method, path string) bool {
	route := strings.TrimPrefix(path, apiRoot)
	switch method {
	case http.MethodGet:
		return strings.HasPrefix(route, "/account/") || route == "/first-run"
	case http.MethodPost:
		return route == "/account/password" || route == "/account/mfa/totp/enroll" || route == "/account/mfa/totp/confirm" ||
			route == "/account/sessions/current/second-factor"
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
