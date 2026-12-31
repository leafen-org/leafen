package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What turning services off keeps in data.db (service_switches.go): the
// services the server's administrators turned off, in the server's settings,
// and what happened to its accounts while a service was off, which it is told
// once it is on again (service_switch_waits.go).

const nativeServiceSwitchesChecksum = "cff4ded8a9af4cf08256b37acf54cfbc83cd4ea04fec86a0f0dac1c4d3b29280"

// serviceAccountWaitsTable keeps, for each service that was off, what
// happened to an account meanwhile: kind serviceWaitChanged, its name or
// address changed; serviceWaitDeparted, it was deleted, with the name and
// photo it showed just before. For a service that is on too, it keeps whoever
// came by its invitation until the service has taken them in
// (service_arrivals.go).
const serviceAccountWaitsTable = "leafen_service_account_waits"

var serviceSwitchesSchema = []string{
	`ALTER TABLE {{leafen_server_settings}} ADD COLUMN [[services_off]] TEXT NOT NULL DEFAULT ''`,
	`CREATE TABLE IF NOT EXISTS {{` + serviceAccountWaitsTable + `}} (
		[[id]] TEXT PRIMARY KEY NOT NULL,
		[[service]] TEXT NOT NULL,
		[[user_id]] TEXT NOT NULL,
		[[kind]] TEXT NOT NULL,
		[[name]] TEXT NOT NULL DEFAULT '',
		[[photo_type]] TEXT NOT NULL DEFAULT '',
		[[photo]] BLOB,
		[[created_at]] INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS [[idx_leafen_service_account_waits_service]] ON {{` + serviceAccountWaitsTable + `}} ([[service]], [[created_at]])`,
	`CREATE INDEX IF NOT EXISTS [[idx_leafen_service_account_waits_user]] ON {{` + serviceAccountWaitsTable + `}} ([[user_id]])`,
}

func ensureNativeServiceSwitchesSchema(app core.App) error {
	for _, statement := range serviceSwitchesSchema {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeServiceSwitchesSchema(app)
}

func validateNativeServiceSwitchesSchema(app core.App) error {
	var columns, tables int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings')
		WHERE [[name]] = 'services_off' AND [[notnull]] = 1 AND [[dflt_value]] = ''''''`).Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'table' AND [[name]] = '` +
		serviceAccountWaitsTable + `'`).Row(&tables); err != nil {
		return err
	}
	if columns != 1 || tables != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
