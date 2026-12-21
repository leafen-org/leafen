package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1001: an SSO connection signs its people in with SAML or with OpenID
// Connect, and the server's generic OIDC login, which its settings held,
// becomes a connection of its own.
//
// What an identity provider was given and what its people have done there
// stays as it is: the moved login keeps the id "oidc", which its return
// address (/auth/providers/oidc/callback), the accounts linked to it
// (_externalAuths) and its return address after an address change
// (leafen_auth_provider_redirects) go by; its client secret moves sealed as
// it was; and its button's name is the same. It goes on signing in whoever
// its provider vouches for, by the server's sign-up policy for someone new,
// and requires nothing of anyone. Google's login stays in the settings.
//
// A login under way remembers which provider it went to, whichever
// connection's that is, and through the 2-step code and the choice of an
// account as well, so a connection that requires single sign-on tells its
// own login from any other.

const (
	oidcProvidersTable = "leafen_oidc_providers"

	// movedOIDCProviderID is the generic OIDC login's id from when the
	// server's settings held it.
	movedOIDCProviderID = "oidc"

	nativeSSOOIDCProvidersVersion  = 1001
	nativeSSOOIDCProvidersName     = "native_sso_oidc_providers"
	nativeSSOOIDCProvidersChecksum = "e906cf04d71f526b8e50b76d449ea8982ad3e91dafcee0485f5a10064c5f6aa1"
)

// retiredOIDCSettingsColumns are the settings' columns that held the generic
// OIDC login.
var retiredOIDCSettingsColumns = []string{
	"oidc_enabled", "oidc_name", "oidc_issuer", "oidc_client_id", "oidc_secret_cipher", "oidc_scopes",
}

const authProviderStateColumns = `[[id]], [[state_hash]], [[provider]], [[settings_revision]], [[issuer]], [[nonce_hash]],
	[[verifier_cipher]], [[redirect_uri]], [[status]], [[expires_at]], [[created_at]], [[updated_at]],
	[[app_return]], [[app_challenge]], [[return_place]]`

var ssoOIDCProvidersSchema = []string{
	`CREATE TABLE {{leafen_oidc_providers}} (
		[[id]] TEXT PRIMARY KEY NOT NULL CHECK (length([[id]]) BETWEEN 1 AND 80),
		[[connection_id]] TEXT NOT NULL UNIQUE REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
		[[enabled]] INTEGER NOT NULL CHECK ([[enabled]] IN (0, 1)),
		[[name]] TEXT NOT NULL DEFAULT '',
		[[issuer]] TEXT NOT NULL DEFAULT '',
		[[client_id]] TEXT NOT NULL DEFAULT '',
		[[secret_cipher]] TEXT NOT NULL DEFAULT '',
		[[scopes]] TEXT NOT NULL DEFAULT 'openid email profile',
		[[people]] TEXT NOT NULL CHECK ([[people]] IN ('anyone', 'domains')),
		[[enforcement]] TEXT NOT NULL DEFAULT 'optional' CHECK ([[enforcement]] IN (
			'optional', 'required_for_verified_domains', 'required_for_all_members'
		)),
		[[account_creation]] TEXT NOT NULL DEFAULT 'off' CHECK ([[account_creation]] IN ('automatic', 'off')),
		[[revision]] INTEGER NOT NULL CHECK ([[revision]] > 0),
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
		[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= 0)
	)`,
	`CREATE INDEX [[idx_leafen_oidc_providers_secret_cipher_presence]] ON {{leafen_oidc_providers}} ([[secret_cipher]])
		WHERE [[secret_cipher]] <> ''`,
	// A login that goes, with its connection as well, takes its accounts'
	// links to it and its return address along.
	`CREATE TRIGGER [[leafen_oidc_provider_gone]] AFTER DELETE ON {{leafen_oidc_providers}}
		BEGIN
			DELETE FROM {{_externalAuths}} WHERE [[provider]] = OLD.[[id]];
			DELETE FROM {{leafen_auth_provider_redirects}} WHERE [[provider]] = OLD.[[id]];
		END`,
	// The logins under way: any connection's provider, not "google" and
	// "oidc" alone, and one an administrator only tries, with what it found.
	`CREATE TABLE {{leafen_auth_provider_states_next}} (
		[[id]] TEXT PRIMARY KEY NOT NULL,
		[[state_hash]] TEXT NOT NULL UNIQUE,
		[[provider]] TEXT NOT NULL CHECK (length([[provider]]) BETWEEN 1 AND 80),
		[[settings_revision]] INTEGER NOT NULL,
		[[issuer]] TEXT NOT NULL,
		[[nonce_hash]] TEXT NOT NULL,
		[[verifier_cipher]] TEXT NOT NULL,
		[[redirect_uri]] TEXT NOT NULL,
		[[status]] TEXT NOT NULL CHECK ([[status]] IN ('pending', 'processing', 'failed', 'consumed')),
		[[expires_at]] INTEGER NOT NULL,
		[[created_at]] INTEGER NOT NULL,
		[[updated_at]] INTEGER NOT NULL,
		[[app_return]] TEXT NOT NULL DEFAULT '',
		[[app_challenge]] TEXT NOT NULL DEFAULT '',
		[[return_place]] TEXT NOT NULL DEFAULT '',
		[[trial]] INTEGER NOT NULL DEFAULT 0 CHECK ([[trial]] IN (0, 1)),
		[[trial_result]] TEXT NOT NULL DEFAULT ''
	)`,
	`INSERT INTO {{leafen_auth_provider_states_next}} (` + authProviderStateColumns + `)
		SELECT ` + authProviderStateColumns + ` FROM {{leafen_auth_provider_states}}`,
	`DROP TABLE {{leafen_auth_provider_states}}`,
	`ALTER TABLE {{leafen_auth_provider_states_next}} RENAME TO {{leafen_auth_provider_states}}`,
	`CREATE INDEX [[leafen_auth_provider_states_expiry_idx]] ON {{leafen_auth_provider_states}} ([[status]], [[expires_at]])`,
	`CREATE INDEX [[idx_leafen_auth_provider_states_secret_cipher_presence]] ON {{leafen_auth_provider_states}} ([[verifier_cipher]])
		WHERE [[verifier_cipher]] <> ''`,
	`CREATE INDEX [[idx_leafen_auth_provider_states_expiry_lookup]] ON {{leafen_auth_provider_states}} ([[expires_at]])`,
	`ALTER TABLE {{leafen_auth_provider_exchanges}} ADD COLUMN [[provider]] TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE {{leafen_auth_mfa_challenges}} ADD COLUMN [[provider]] TEXT NOT NULL DEFAULT ''`,
	// What the provider said of the person, for the account they choose.
	`ALTER TABLE {{leafen_auth_provider_choices}} ADD COLUMN [[claims]] TEXT NOT NULL DEFAULT ''`,
}

func ensureNativeSSOOIDCProvidersSchema(app core.App) error {
	for _, statement := range ssoOIDCProvidersSchema {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := moveGenericOIDCToConnection(app); err != nil {
		return err
	}
	for _, column := range retiredOIDCSettingsColumns {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_server_settings}} DROP COLUMN [[` + column + `]]`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSSOOIDCProvidersSchema(app)
}

// moveGenericOIDCToConnection makes an SSO connection of the generic OIDC
// login the server's settings hold, on or off; settings that never held one
// make none. The login's revision goes on from the settings', so one under
// way through the upgrade comes back to the settings it left with.
func moveGenericOIDCToConnection(app core.App) error {
	settings := struct {
		Enabled  int    `db:"oidc_enabled"`
		Name     string `db:"oidc_name"`
		Issuer   string `db:"oidc_issuer"`
		ClientID string `db:"oidc_client_id"`
		Cipher   string `db:"oidc_secret_cipher"`
		Scopes   string `db:"oidc_scopes"`
		Revision int    `db:"revision"`
	}{}
	err := app.DB().NewQuery(`SELECT [[oidc_enabled]], [[oidc_name]], [[oidc_issuer]], [[oidc_client_id]],
			[[oidc_secret_cipher]], [[oidc_scopes]], [[revision]]
		FROM {{leafen_server_settings}} WHERE [[id]] = 'default'`).One(&settings)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if settings.Enabled != 1 && settings.Issuer == "" && settings.ClientID == "" && settings.Cipher == "" {
		return nil
	}
	name := strings.TrimSpace(settings.Name)
	if name == "" {
		name = "OIDC"
	}
	connectionName := name
	if runes := []rune(connectionName); len(runes) > 100 {
		connectionName = strings.TrimSpace(string(runes[:100]))
	}
	now := time.Now().UTC().UnixMilli()
	connectionID := core.GenerateDefaultRandomId()
	if _, err := app.DB().Insert(ssoConnectionsTable, dbx.Params{
		"id": connectionID, "name": connectionName, "revision": 1, "created_by": "", "created_at": now, "updated_at": now,
	}).Execute(); err != nil {
		return err
	}
	_, err = app.DB().Insert(oidcProvidersTable, dbx.Params{
		"id": movedOIDCProviderID, "connection_id": connectionID, "enabled": boolInt(settings.Enabled == 1), "name": name,
		"issuer": settings.Issuer, "client_id": settings.ClientID, "secret_cipher": settings.Cipher, "scopes": settings.Scopes,
		"people": oidcPeopleAnyone, "enforcement": samlEnforcementOptional, "account_creation": samlAccountCreationOff,
		"revision": max(settings.Revision, 1), "created_at": now, "updated_at": now,
	}).Execute()
	return err
}

func validateNativeSSOOIDCProvidersSchema(app core.App) error {
	for table, columns := range map[string][]string{
		oidcProvidersTable: {"id", "connection_id", "enabled", "name", "issuer", "client_id", "secret_cipher", "scopes",
			"people", "enforcement", "account_creation", "revision", "created_at", "updated_at"},
		authProviderStatesTable:    {"provider", "return_place", "trial", "trial_result"},
		authProviderExchangesTable: {"provider"},
		authProviderChoicesTable:   {"claims"},
		authMFAChallengesTable:     {"provider"},
	} {
		if err := requireTableColumns(app, table, columns); err != nil {
			return err
		}
	}
	var left int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_server_settings') WHERE [[name]] LIKE 'oidc!_%' ESCAPE '!'`).
		Row(&left); err != nil {
		return err
	}
	if left != 0 || app.HasTable("leafen_auth_provider_states_next") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// ssoOIDCBaselineRetired is what of the schema baseline 1001 took out.
var ssoOIDCBaselineRetired = func() map[string]schemaBaselineRetirement {
	retired := map[string]schemaBaselineRetirement{}
	for _, column := range retiredOIDCSettingsColumns {
		retired["leafen_server_settings."+column] = schemaBaselineRetirement{nativeSSOOIDCProvidersVersion, nativeSSOOIDCProvidersName}
	}
	return retired
}()
