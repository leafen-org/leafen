package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// This migration keeps, beside a mail asked for at the login screen that
// didn't go, why it didn't, by Leafen's own code (auth_mail_failure.go). It
// isn't known of those that failed before.
var authMailFailureSQL = []string{
	"ALTER TABLE `" + authMessagesTable + "` ADD COLUMN `failure_code` TEXT NOT NULL DEFAULT '' CHECK (length(`failure_code`) <= 64)",
	"CREATE INDEX `leafen_auth_messages_failure_idx` ON `" + authMessagesTable + "` (`updated_at`) WHERE `failure_code` <> ''",
}

func ensureNativeAuthMailFailureSchema(app core.App) error {
	for _, statement := range authMailFailureSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeAuthMailFailureSchema(app)
}

func validateNativeAuthMailFailureSchema(app core.App) error {
	var kept int
	if err := app.DB().NewQuery("SELECT (SELECT COUNT(*) FROM pragma_table_info({:table}) WHERE `name` = 'failure_code' AND `notnull` = 1) + " +
		"(SELECT COUNT(*) FROM pragma_index_list({:table}) WHERE `name` = 'leafen_auth_messages_failure_idx')").
		Bind(dbx.Params{"table": authMessagesTable}).Row(&kept); err != nil {
		return err
	}
	if kept != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": " + authMessagesTable + " doesn't keep why a mail wasn't sent")
	}
	return nil
}
