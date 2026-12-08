package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 929 keeps when a connection's key's life was last set apart from
// its making: a kept key held to the life its person chose — a connection
// text's, an allowed request's or the connect command's
// (holdKeptKeyToCodeLife) — counts that life from then (mcpKeyLifeFrom), so
// its key made again on its page takes that life and its end is told of in
// that life's time. Its making (token_made_at) stays the key's own: when its
// page says it was last refreshed, and what its organizations' key policy
// judges. 0 for a key never held so.

func ensureNativeMCPKeyLifeFromSchema(app core.App) error {
	if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_mcp_connections}}
		ADD COLUMN [[key_life_from]] INTEGER NOT NULL DEFAULT 0 CHECK ([[key_life_from]] >= 0)`).Execute(); err != nil {
		return err
	}
	return validateNativeMCPKeyLifeFromSchema(app)
}

func validateNativeMCPKeyLifeFromSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_mcp_connections')
		WHERE [[name]] = 'key_life_from' AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
