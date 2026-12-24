package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list key taken back because its account logged out of the page that
// gave it says so to the pages holding it, which drop that account from
// their menus, and so does every key of an account closed; one taken back otherwise — the person withdrew it in Settings
// › Server accounts, or its login was ended from elsewhere: another device,
// a changed password, an administrator — stays as it was, its pages offering
// to connect again, so a person's other computers keep the group and take it
// up once they log in there. A key taken back before the reason was kept has
// none.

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

// switcherKeyAccountClosedSQL is whether a key's account is closed: the pages
// holding its keys drop it as one that logged out, as there is no account to
// connect again.
const switcherKeyAccountClosedSQL = `EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[state]]
	WHERE [[state]].[[user_id]] = {{leafen_switcher_keys}}.[[user_id]] AND [[state]].[[status]] IN ('` + administratorAccountStatusDeleting + `', '` + administratorAccountStatusDeleted + `'))`

// keepClosedAccountSwitcherKeys leaves of a closed account's keys only that
// they ended, for the pages that still hold them to hear it: nothing of where
// or on which device they were read.
func keepClosedAccountSwitcherKeys(app core.App, userID string, now int64) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[holder]] = 'closed', [[session_id]] = '', [[user_agent]] = '', [[used_at]] = 0,
		[[revoked_at]] = CASE WHEN [[revoked_at]] = 0 THEN {:now} ELSE [[revoked_at]] END WHERE [[user_id]] = {:user}`).
		Bind(dbx.Params{"now": now, "user": userID}).Execute()
	return err
}
