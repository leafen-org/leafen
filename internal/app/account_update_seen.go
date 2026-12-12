package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A newer Leafen marks the lines that lead to Server admin → Updates — the
// services' "Server admin" link, the settings' "Server admin" line and the
// page's Updates section — for each administrator until they open Updates
// while it is out: their account keeps the newest version they saw there,
// beside its display preferences (account_display_preferences.go carries it
// as updateSeenVersion), so it is seen on every device of theirs at once. A
// newer version than that marks them again, and a security release stays
// marked until the server runs it. The settings' answer carries the version
// the administrator asking saw and whether the lines are marked for them
// (updates.seenVersion, updates.marked); every screen draws the mark from it.

func ensureNativeAccountUpdateSeenSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_account_display_preferences}}
		ADD COLUMN [[update_seen_version]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativeAccountUpdateSeenSchema(app)
}

func validateNativeAccountUpdateSeenSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_account_display_preferences')
		WHERE [[name]] = 'update_seen_version' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// validUpdateSeenVersion holds what an account keeps as seen to a release's
// version, or none.
func validUpdateSeenVersion(version string) bool {
	if version == "" {
		return true
	}
	_, ok := parseReleaseVersion(version)
	return ok
}

// newerSeenVersion is what the account keeps once a screen says it saw
// `shown`: the newer of that and what it kept, so a screen that read an older
// list gives no mark back to a version seen elsewhere.
func newerSeenVersion(kept, shown string) string {
	keptVersion, keptOK := parseReleaseVersion(kept)
	shownVersion, shownOK := parseReleaseVersion(shown)
	if keptOK && (!shownOK || compareReleaseVersions(shownVersion, keptVersion) <= 0) {
		return kept
	}
	return shown
}

// updatesMarked is whether the lines to Updates mark the newer version for
// an administrator who saw `seen` there: a newer version than they saw, or a
// security release whatever they saw.
func updatesMarked(updates administratorUpdateSettings, seen string) bool {
	if !updates.Newer {
		return false
	}
	if updates.Security {
		return true
	}
	latest, latestOK := parseReleaseVersion(updates.LatestVersion)
	saw, sawOK := parseReleaseVersion(seen)
	return !latestOK || !sawOK || compareReleaseVersions(saw, latest) < 0
}

// loadAccountUpdateSeenVersion is the newest version a person saw in Server
// admin → Updates; none when they haven't, or it isn't read.
func loadAccountUpdateSeenVersion(app core.App, userID string) string {
	var seen string
	// dropped read: one unread marks the newer version, as before it was seen
	if err := app.DB().NewQuery(`
		SELECT [[update_seen_version]] FROM {{leafen_account_display_preferences}} WHERE [[owner_id]] = {:ownerId}
	`).Bind(dbx.Params{"ownerId": userID}).Row(&seen); err != nil || !validUpdateSeenVersion(seen) {
		return ""
	}
	return seen
}

// projectAdministratorSettingsFor is the server's settings as the
// administrator asking reads them: the update's mark is theirs.
func projectAdministratorSettingsFor(event *core.RequestEvent, settings storedAdministratorSettings) administratorSettingsResponse {
	response := projectAdministratorSettings(event.App, settings, authProviderReturnOrigin(event))
	if user, ok := authenticatedUser(event); ok {
		response.Updates.SeenVersion = loadAccountUpdateSeenVersion(event.App, user.Id)
		response.Updates.Marked = updatesMarked(response.Updates, response.Updates.SeenVersion)
	}
	return response
}
