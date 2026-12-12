package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// An app on this server — the pages today, the messenger and the drive
// later — signs no one in. The server holds the people and how they sign in:
// its sign-in screens (the web's components/auth/commonSignIn.ts) and its
// sessions, which every request's sign-in is checked against before an app
// sees it (validateBrowserSession). An app may ask more of a person's
// sign-in before letting them in — 2-step verification, as an organization
// asks of a workspace's guests — but never adds a way in of its own: it asks
// here, the one check of the server's sign-in that every app uses. A program
// outside Leafen signs in to an app with an app password the person makes on
// their account's page (app_platform_endpoint_sign_in.go), not with a
// sign-in the app keeps.

// appEntryRule is what an app asks of a sign-in on top of the server's own.
type appEntryRule struct {
	// SecondFactor asks that the person's sign-in went through a second
	// factor — a 2-step code, a passkey or its sign-in provider's assurance.
	SecondFactor bool
}

// appEntryAllowed says whether the person's sign-in meets the app's rule.
// Access checks take the person, not the request's session, so a second
// factor counts when every live sign-in of the account has one
// (accountSessionsCarrySecondFactor): the one asking has, whichever it is.
func appEntryAllowed(app core.App, principalID string, rule appEntryRule) (bool, error) {
	if rule.SecondFactor {
		proven, err := accountSessionsCarrySecondFactor(app, principalID)
		if err != nil || !proven {
			return false, err
		}
	}
	return true, nil
}
