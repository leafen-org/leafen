package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A connection's OIDC login keeps whether the server reaches its provider on
// the server's own computer and network too: when a server administrator
// gave its issuer (auth_provider_reach.go). A login from before is taken as
// a server administrator's where only they could have given it — the one the
// server's settings held, or one of a connection with no administrators of
// its own —, and as its connection's administrators' otherwise, until a
// server administrator gives it an issuer.

const (
	nativeOIDCServerNetworkChecksum = "2c7eca3cb21523d3e0e3773156096e26de8082703f94d0a47e93f8784ccc114b"
)

func ensureNativeOIDCServerNetworkSchema(app core.App) error {
	for _, statement := range []string{
		`ALTER TABLE {{leafen_oidc_providers}}
			ADD COLUMN [[server_network]] INTEGER NOT NULL DEFAULT 0 CHECK ([[server_network]] IN (0, 1))`,
		`UPDATE {{leafen_oidc_providers}} SET [[server_network]] = 1
			WHERE [[id]] = {:moved} OR NOT EXISTS (SELECT 1 FROM {{leafen_sso_connection_administrators}} [[held]]
				WHERE [[held]].[[connection_id]] = {{leafen_oidc_providers}}.[[connection_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{"moved": movedOIDCProviderID}).Execute(); err != nil {
			return err
		}
	}
	return validateNativeOIDCServerNetworkSchema(app)
}

func validateNativeOIDCServerNetworkSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info({:table})
		WHERE [[name]] = 'server_network' AND [[notnull]] = 1`).Bind(dbx.Params{"table": oidcProvidersTable}).Row(&columns); err != nil {
		return err
	}
	if columns != 1 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the OIDC logins don't keep whether the server reaches them on its network")
	}
	return nil
}
