package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What each person said of a page plugin that asked where they are
// (app_platform_location.go): let is whether it may know. No row is someone
// who wasn't asked yet, and nobody has one as the table is made: a plugin that
// knew by the browser's answer to Leafen has to ask.

const appLocationsTable = "leafen_app_locations"

func ensureNativeAppLocationsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{` + appLocationsTable + `}} (
			[[install_id]] TEXT NOT NULL REFERENCES {{leafen_app_installs}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[let]] INTEGER NOT NULL CHECK ([[let]] IN (0, 1)),
			[[created]] INTEGER NOT NULL,
			PRIMARY KEY ([[install_id]], [[user_id]])
		)`,
		`CREATE INDEX [[idx_leafen_app_locations_user]] ON {{` + appLocationsTable + `}} ([[user_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAppLocationsSchema(app)
}

func validateNativeAppLocationsSchema(app core.App) error {
	columns, err := app.TableColumns(appLocationsTable)
	if err != nil {
		return err
	}
	if len(columns) != 4 {
		return errors.New("what people let page plugins know of where they are has no table")
	}
	return nil
}

// forgetAppLocationsLet forgets every yes as the server's data goes back to an
// earlier time: one taken back since would stand once more. A no stays.
func forgetAppLocationsLet(app core.App) error {
	_, err := app.DB().NewQuery(`DELETE FROM {{` + appLocationsTable + `}} WHERE [[let]] = 1`).Execute()
	return err
}
