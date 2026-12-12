package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 932 gives an API token connection what Notion's token rotation
// needs (notion_internal_connection_token_exchange.go): its client ID, the
// lifetime each new token gets ("" for none, as before), when its token was
// first used, whether the token it had before was left by an exchange — then
// it works until the new one is first used —, its signing keys and the
// client assertions it took. Connections made before get a client ID; one
// whose token ends a known lifetime after its making keeps that lifetime for
// its new tokens, and the tokens they hold count as used.

const (
	internalConnectionSigningKeysTable = "leafen_notion_internal_connection_signing_keys"
	internalConnectionAssertionsTable  = "leafen_notion_internal_connection_assertions"
)

func ensureNativeInternalConnectionTokenRotationSchema(app core.App) error {
	day := int64(24 * 60 * 60 * 1000)
	for _, statement := range []string{
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[client_id]] TEXT NOT NULL DEFAULT ''`,
		`UPDATE {{leafen_notion_internal_connections}} SET [[client_id]] = lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-4' ||
			substr(hex(randomblob(2)), 2) || '-' || substr('89ab', 1 + (abs(random()) % 4), 1) || substr(hex(randomblob(2)), 2) || '-' ||
			hex(randomblob(6))) WHERE [[client_id]] = ''`,
		`CREATE UNIQUE INDEX [[idx_leafen_notion_internal_connections_client]]
			ON {{leafen_notion_internal_connections}} ([[client_id]]) WHERE [[client_id]] <> ''`,
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[token_lifetime]] TEXT NOT NULL DEFAULT ''
			CHECK ([[token_lifetime]] IN ('', '7d', '30d', '90d', '180d', '1y'))`,
		`UPDATE {{leafen_notion_internal_connections}} SET [[token_lifetime]] = CASE [[expires_at]] - [[token_made_at]]
			WHEN 7 * {:day} THEN '7d' WHEN 30 * {:day} THEN '30d' WHEN 90 * {:day} THEN '90d' WHEN 180 * {:day} THEN '180d'
			WHEN 365 * {:day} THEN '1y' WHEN 366 * {:day} THEN '1y' ELSE '' END WHERE [[expires_at]] > 0`,
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[token_used_at]] INTEGER NOT NULL DEFAULT 0
			CHECK ([[token_used_at]] >= 0)`,
		`UPDATE {{leafen_notion_internal_connections}} SET [[token_used_at]] = max([[token_made_at]], 1)`,
		`ALTER TABLE {{leafen_notion_internal_connections}} ADD COLUMN [[previous_token_exchanged]] INTEGER NOT NULL DEFAULT 0
			CHECK ([[previous_token_exchanged]] IN (0, 1))`,
		`CREATE TABLE {{` + internalConnectionSigningKeysTable + `}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_notion_internal_connections}} ([[id]]) ON DELETE CASCADE,
			[[key_id]] TEXT NOT NULL CHECK (length([[key_id]]) BETWEEN 1 AND 256),
			[[thumbprint]] TEXT NOT NULL,
			[[algorithm]] TEXT NOT NULL CHECK ([[algorithm]] IN ('ES256', 'RS256')),
			[[public_key]] TEXT NOT NULL,
			[[created_at]] INTEGER NOT NULL,
			[[revoked_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[revoked_at]] >= 0),
			[[last_used_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[last_used_at]] >= 0),
			UNIQUE ([[connection_id]], [[key_id]]),
			UNIQUE ([[connection_id]], [[thumbprint]])
		)`,
		`CREATE TABLE {{` + internalConnectionAssertionsTable + `}} (
			[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_notion_internal_connections}} ([[id]]) ON DELETE CASCADE,
			[[assertion_id]] TEXT NOT NULL,
			[[ends_at]] INTEGER NOT NULL,
			PRIMARY KEY ([[connection_id]], [[assertion_id]])
		) WITHOUT ROWID`,
		`CREATE INDEX [[idx_leafen_notion_internal_connection_assertions_ends]]
			ON {{` + internalConnectionAssertionsTable + `}} ([[ends_at]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(map[string]any{"day": day}).Execute(); err != nil {
			return err
		}
	}
	return validateNativeInternalConnectionTokenRotationSchema(app)
}

func validateNativeInternalConnectionTokenRotationSchema(app core.App) error {
	var columns, tables, indexes int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_notion_internal_connections')
		WHERE [[name]] IN ('client_id', 'token_lifetime', 'token_used_at', 'previous_token_exchanged') AND [[notnull]] = 1`).
		Row(&columns); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'table'
		AND [[name]] IN ('` + internalConnectionSigningKeysTable + `', '` + internalConnectionAssertionsTable + `')`).Row(&tables); err != nil {
		return err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM [[sqlite_master]] WHERE [[type]] = 'index'
		AND [[name]] IN ('idx_leafen_notion_internal_connections_client', 'idx_leafen_notion_internal_connection_assertions_ends')`).
		Row(&indexes); err != nil {
		return err
	}
	if columns != 4 || tables != 2 || indexes != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
