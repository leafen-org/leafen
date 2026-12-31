package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How many calls each address of a page plugin's hooks refused on a day, and
// when and why the last of them (app_platform_hook_refused.go): the hook's own
// address, or the one made for an organization (tenancy). A day is written as
// "2006-01-02".

const appHookRefusalsTable = "leafen_app_hook_refusals"

func ensureNativeAppHookRefusalsSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`CREATE TABLE {{` + appHookRefusalsTable + `}} (
			[[install_id]] TEXT NOT NULL REFERENCES {{leafen_app_installs}} ([[id]]) ON DELETE CASCADE,
			[[hook]] TEXT NOT NULL,
			[[tenancy]] TEXT NOT NULL,
			[[day]] TEXT NOT NULL,
			[[count]] INTEGER NOT NULL CHECK ([[count]] > 0),
			[[last_at]] INTEGER NOT NULL,
			[[why]] TEXT NOT NULL,
			PRIMARY KEY ([[install_id]], [[hook]], [[tenancy]], [[day]])
		)`).Execute(); err != nil {
		return err
	}
	return validateNativeAppHookRefusalsSchema(app)
}

func validateNativeAppHookRefusalsSchema(app core.App) error {
	columns, err := app.TableColumns(appHookRefusalsTable)
	if err != nil {
		return err
	}
	if len(columns) != 7 {
		return errors.New("the calls page plugins' hooks refused have no table")
	}
	return nil
}
