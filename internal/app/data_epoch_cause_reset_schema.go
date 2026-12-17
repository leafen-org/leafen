package app

import (
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 961 lets the data epoch say the server was reset to an empty one
// (server_reset.go), as it says a restore, its undoing, a takeover or a move.
// The causes the column takes are SQLite's own check, so the one-row table is
// made again with 'reset' among them and its row copied over, as migration
// 913 did for a migration's kept readings.

func ensureNativeDataEpochCauseResetSchema(app core.App) error {
	for _, statement := range []string{
		"CREATE TABLE `leafen_data_epoch_next` (" +
			"`id` TEXT PRIMARY KEY NOT NULL CHECK (`id` = 'current'), " +
			"`epoch` TEXT NOT NULL CHECK (length(`epoch`) = 32), " +
			"`changed_at` INTEGER NOT NULL CHECK (`changed_at` >= 0), " +
			"`cause` TEXT NOT NULL DEFAULT '' CHECK (`cause` IN ('', 'restore', 'undo', 'takeover', 'move', 'reset')))",
		"INSERT INTO `leafen_data_epoch_next` (`id`, `epoch`, `changed_at`, `cause`) " +
			"SELECT `id`, `epoch`, `changed_at`, `cause` FROM `leafen_data_epoch`",
		"DROP TABLE `leafen_data_epoch`",
		"ALTER TABLE `leafen_data_epoch_next` RENAME TO `leafen_data_epoch`",
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeDataEpochCauseResetSchema(app)
}

func validateNativeDataEpochCauseResetSchema(app core.App) error {
	var table string
	if err := app.DB().NewQuery("SELECT COALESCE((SELECT `sql` FROM `sqlite_master` WHERE `type` = 'table' AND `name` = 'leafen_data_epoch'), '')").
		Row(&table); err != nil {
		return err
	}
	if !strings.Contains(table, "'reset'") || !strings.Contains(table, "'move'") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
