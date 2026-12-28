package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1053: whose a page plugin's outside login is at its service, where the
// service said, and the client it was connected with (saveAppOAuthTokens): a
// service may give no refresh token to a login that has one, and the one kept
// is that login's only while both are the same. Of the logins kept before,
// neither is known, and nothing is made up for them.

const nativeAppLoginAccountChecksum = "79c6a3ffceb4ed10ec0c172f4bac5903efee534b6355253ca1b429a6b6746178"

func ensureNativeAppLoginAccountSchema(app core.App) error {
	for _, column := range []string{"client", "account"} {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{` + appOAuthTokensTable + `}} ADD COLUMN [[` + column + `]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAppLoginAccountSchema(app)
}

func validateNativeAppLoginAccountSchema(app core.App) error {
	var kept int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('` + appOAuthTokensTable + `') WHERE [[name]] IN ('client', 'account')`).Row(&kept); err != nil {
		return err
	}
	if kept != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": whose an app's outside login is isn't kept")
	}
	return nil
}
