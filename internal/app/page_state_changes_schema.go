package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 987 keeps when each part of a page's state was last changed
// (page_state_changes.go): leafen_page_state_changes has at most a row a
// part, for a page or a database item's page whose lock, archive, place or
// trash was changed since. It starts empty, and a page with no row is one
// whose changes aren't known. A page's rows go with the page.

const pageStateChangesTable = "leafen_page_state_changes"

func ensureNativePageStateChangesSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`
		CREATE TABLE {{leafen_page_state_changes}} (
			[[page_id]] TEXT NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[part]] TEXT NOT NULL CHECK ([[part]] IN ('lock','archive','place','trash')),
			[[change_id]] TEXT NOT NULL,
			[[made_at]] INTEGER NOT NULL CHECK ([[made_at]] >= 0),
			PRIMARY KEY ([[page_id]], [[part]])
		) WITHOUT ROWID
	`).Execute(); err != nil {
		return err
	}
	return validateNativePageStateChangesSchema(app)
}

func validateNativePageStateChangesSchema(app core.App) error {
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
		Bind(dbx.Params{"table": pageStateChangesTable}).Column(&held); err != nil {
		return err
	}
	if strings.Join(held, ",") != "page_id,part,change_id,made_at" {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + pageStateChangesTable + " doesn't have the columns of a page's last changes")
	}
	return nil
}
