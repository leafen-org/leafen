package app

import (
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where a sign-in came from beside its user agent: Leafen's own app's
// window. The Mac app's window names itself as Safari does and the Windows
// app's as Edge does (desktop/main.go safariUserAgentName), so the user
// agent alone tells the app from a browser on neither. The window says so
// itself: its own page is the packaged client's, whose origin a browser's
// page can't send (packaged_client.go), and a server's page it shows on a
// visit to a service (desktop/service_visit.go) sends appWindowHeader with
// the requests that sign in (web/src/apiTransport.ts). The sign-in log and
// the session keep it (app_window), and a service reads the app on a
// computer as account.ClientDesktop. Any program can send either, so it only
// names where a sign-in came from and never decides what anyone may do.

// appWindowHeader is what a server's page in the app's window sends with a
// request that signs in.
const appWindowHeader = "X-Leafen-App-Window"

// requestFromAppWindow says whether a request says it comes from Leafen's
// own app's window.
func requestFromAppWindow(request *http.Request) bool {
	return isPackagedClientOrigin(strings.TrimSpace(request.Header.Get("Origin"))) ||
		strings.TrimSpace(request.Header.Get(appWindowHeader)) == "1"
}

// appWindowFlag is the app_window column's value for a sign-in.
func appWindowFlag(appWindow bool) int {
	if appWindow {
		return 1
	}
	return 0
}

// signInDevice names a sign-in's device as a service reads it ("macOS ·
// Chrome"): the app's window by its system and the app's name ("macOS ·
// Leafen app"), else the browser and its system (userAgentSummary).
func signInDevice(userAgent string, appWindow bool) string {
	return signInDeviceIn(userAgent, appWindow, "")
}

// signInDeviceIn is signInDevice for words a person reads in the language.
func signInDeviceIn(userAgent string, appWindow bool, language string) string {
	if appWindow {
		return strings.Trim(userAgentSystem(userAgent)+" · "+saysLeafenApp.in(language), " ·")
	}
	return userAgentSummary(userAgent)
}

// Migration 979 keeps, on each sign-in in the log and on each session, whether
// it came from Leafen's own app's window; every one kept before it is said to
// be a browser's, as before.
var signInAppWindowSQL = []string{
	"ALTER TABLE `" + authSessionsTable + "` ADD COLUMN `app_window` INTEGER NOT NULL DEFAULT 0 CHECK (`app_window` IN (0, 1))",
	"ALTER TABLE `" + authAuditEventsTable + "` ADD COLUMN `app_window` INTEGER NOT NULL DEFAULT 0 CHECK (`app_window` IN (0, 1))",
}

func ensureNativeSignInAppWindowSchema(app core.App) error {
	for _, statement := range signInAppWindowSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSignInAppWindowSchema(app)
}

func validateNativeSignInAppWindowSchema(app core.App) error {
	for _, table := range []string{authSessionsTable, authAuditEventsTable} {
		var columns int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info('" + table + "') " +
			"WHERE `name` = 'app_window' AND `notnull` = 1 AND `dflt_value` = '0'").Row(&columns); err != nil {
			return err
		}
		if columns != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
