package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1034 keeps, on each session, when its person last proved it is
// them (sign_in_proved.go), and on the codes a sign-in gives an app or
// another device, that sign-in's. It isn't known of the sessions there are,
// and is left so; a code there already carries none.
var signInProvedSQL = []string{
	"ALTER TABLE `" + authSessionsTable + "` ADD COLUMN `proved_at` INTEGER CHECK (`proved_at` >= 0)",
	"ALTER TABLE `leafen_auth_app_sign_ins` ADD COLUMN `proved_at` INTEGER NOT NULL DEFAULT 0 CHECK (`proved_at` >= 0)",
	"ALTER TABLE `" + accountDeviceCodesTable + "` ADD COLUMN `proved_at` INTEGER NOT NULL DEFAULT 0 CHECK (`proved_at` >= 0)",
}

func ensureNativeSignInProvedSchema(app core.App) error {
	for _, statement := range signInProvedSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSignInProvedSchema(app)
}

func validateNativeSignInProvedSchema(app core.App) error {
	for table, always := range map[string]int{authSessionsTable: 0, "leafen_auth_app_sign_ins": 1, accountDeviceCodesTable: 1} {
		var columns int
		if err := app.DB().NewQuery("SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE `name` = 'proved_at' AND `notnull` = {:always}").
			Bind(dbx.Params{"table": table, "always": always}).Row(&columns); err != nil {
			return err
		}
		if columns != 1 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + table + " doesn't keep when its person last proved it is them")
		}
	}
	return nil
}
