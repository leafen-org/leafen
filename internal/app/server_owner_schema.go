package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 953 gives the server its owner (administrator_account_role.go):
// one of its administrators, marked on their administrator row, so the seat
// goes with that row and there is never more than one. The list of accounts
// is read again when the seat moves, as it is when an administrator comes or
// goes. A server that had administrators already takes as its owner the one
// who set it up while still an active administrator, else the active
// administrator who has been one longest; one with no active administrator
// has none until `leafen account set-owner` names one. An old backup restored
// comes in through the same step.

const serverOwnerIndexName = "idx_leafen_administrators_owner"

var serverOwnerSchemaSQL = []string{
	`ALTER TABLE {{leafen_administrators}} ADD COLUMN [[server_owner]] INTEGER NOT NULL DEFAULT 0 CHECK ([[server_owner]] IN (0, 1))`,
	`CREATE UNIQUE INDEX [[` + serverOwnerIndexName + `]] ON {{leafen_administrators}} ([[server_owner]]) WHERE [[server_owner]] = 1`,
	`CREATE TRIGGER [[leafen_administrator_account_admin_owner_update]] AFTER UPDATE OF [[server_owner]] ON {{leafen_administrators}}
		WHEN NEW.[[server_owner]]<>OLD.[[server_owner]] BEGIN
			UPDATE {{leafen_administrator_account_directory_authority}}
			SET [[revision]]=[[revision]]+1,[[updated_at]]=unixepoch('subsec')*1000 WHERE [[id]]='default';
		END`,
	`UPDATE {{leafen_administrators}} SET [[server_owner]] = 1 WHERE [[user_id]] = (
		SELECT [[administrator]].[[user_id]] FROM {{leafen_administrators}} [[administrator]]
		JOIN {{leafen_administrator_account_states}} [[state]] ON [[state]].[[user_id]] = [[administrator]].[[user_id]]
		LEFT JOIN {{leafen_server_settings}} [[settings]] ON [[settings]].[[id]] = 'default'
		WHERE [[state]].[[status]] = 'active'
		ORDER BY [[administrator]].[[user_id]] = COALESCE([[settings]].[[setup_admin_id]], '') DESC,
			[[administrator]].[[created_at]], [[administrator]].[[user_id]]
		LIMIT 1)`,
}

func ensureNativeServerOwnerSchema(app core.App) error {
	for _, statement := range serverOwnerSchemaSQL {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeServerOwnerSchema(app)
}

func validateNativeServerOwnerSchema(app core.App) error {
	var parts int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_table_info('leafen_administrators') WHERE [[name]] = 'server_owner' AND [[notnull]] = 1)
		+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'index' AND [[name]] = '` + serverOwnerIndexName + `')
		+ (SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] = 'leafen_administrator_account_admin_owner_update')`).
		Row(&parts); err != nil {
		return err
	}
	if parts != 3 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
