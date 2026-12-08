package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 930 keeps the life of the key a refresh left working — when it
// was made (previous_token_made_at) and when it was to end
// (previous_token_expires_at, 0 for none) — beside its hash and until when it
// works, on an MCP token's or agent connection's row and an API token
// connection's: the key policy judges that key by its own life
// (key_refresh_left.go). 0 and 0 for one left before they were kept: judged
// from its row's making, with no end.

var keyRefreshLeftTables = []string{"leafen_mcp_connections", "leafen_notion_internal_connections"}

func ensureNativeKeyRefreshLeftLifeSchema(app core.App) error {
	for _, table := range keyRefreshLeftTables {
		for _, column := range []string{"previous_token_made_at", "previous_token_expires_at"} {
			if _, err := app.DB().NewQuery(`ALTER TABLE {{` + table + `}}
				ADD COLUMN [[` + column + `]] INTEGER NOT NULL DEFAULT 0 CHECK ([[` + column + `]] >= 0)`).Execute(); err != nil {
				return err
			}
		}
	}
	return validateNativeKeyRefreshLeftLifeSchema(app)
}

func validateNativeKeyRefreshLeftLifeSchema(app core.App) error {
	for _, table := range keyRefreshLeftTables {
		var columns int
		if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('` + table + `')
			WHERE [[name]] IN ('previous_token_made_at', 'previous_token_expires_at') AND [[notnull]] = 1`).Row(&columns); err != nil {
			return err
		}
		if columns != 2 {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
