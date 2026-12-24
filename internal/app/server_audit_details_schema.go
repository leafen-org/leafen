package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A line of the server audit log's changes keeps, beside what it was before
// and after, what else it says as JSON (serverAuditDetails): the agent the
// change came through, and for one of an app which app and which of its parts.
// The lines kept before the column say none of it: nothing is made up for them.

const serverAuditEventsTable = "leafen_server_settings_audit_events"

func ensureNativeServerAuditDetailsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{` + serverAuditEventsTable + `}} ADD COLUMN [[details]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
		return err
	}
	return validateNativeServerAuditDetailsSchema(app)
}

func validateNativeServerAuditDetailsSchema(app core.App) error {
	return requireAuditDetails(app, serverAuditEventsTable)
}
