package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list key taken back because its account logged out of the page that
// gave it says so to the pages holding it, which drop that account from
// their menus; one taken back otherwise — the person withdrew it in Settings
// › Server accounts — stays as it was, its pages offering to connect again.
// A key taken back before the reason was kept has none.

const switcherKeySignedOut = "signed_out"

var errSwitcherKeySignedOut = errors.New(errorCodeSwitcherKeySignedOut)

func ensureNativeSwitcherKeySignedOutSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_switcher_keys}} ADD COLUMN [[revoked_reason]]
		TEXT NOT NULL DEFAULT '' CHECK ([[revoked_reason]] IN ('', 'signed_out'))`).Execute(); err != nil {
		return err
	}
	return validateNativeSwitcherKeySignedOutSchema(app)
}

func validateNativeSwitcherKeySignedOutSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_switcher_keys')
		WHERE [[name]] = 'revoked_reason' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// switcherKeyRevokeReason is the reason a request to take a key back gives:
// "signed-out" as its account logs out, else none.
func switcherKeyRevokeReason(event *core.RequestEvent) string {
	if event.Request.URL.Query().Get("reason") == "signed-out" {
		return switcherKeySignedOut
	}
	return ""
}

// switcherKeyEndedBySignOut is whether a key no longer read was taken back as
// its account logged out.
func switcherKeyEndedBySignOut(app core.App, key string) (bool, error) {
	var reason string
	err := app.DB().NewQuery(`SELECT [[revoked_reason]] FROM {{leafen_switcher_keys}}
		WHERE [[key_hash]] = {:hash} AND [[revoked_at]] > 0`).Bind(dbx.Params{"hash": switcherKeyHash(key)}).Row(&reason)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return reason == switcherKeySignedOut, err
}
