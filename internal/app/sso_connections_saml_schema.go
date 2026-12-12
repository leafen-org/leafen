package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 947: a SAML provider belongs to an SSO connection, one each, instead of an
// organization. SQLite keeps a column's reference with its table, so the
// providers' table is made again, and with it the tables of its sign-ins in
// progress (their requests, assertions kept against replay and completions),
// which refer to it and would go with the old one: their rows are set aside
// first and put back. A provider keeps its id, which its metadata and
// sign-in addresses carry, so an identity provider set up before goes on as
// it was. The workspace a provider's organization linked, which its
// newcomers joined, is no part of sign-in now: it becomes the documents' own
// rule for each verified domain of the connection (sso_arrivals.go), so a
// company's new people still land in it after the upgrade.

const (
	nativeSSOSAMLProvidersVersion = 947
	nativeSSOSAMLProvidersName    = "native_sso_saml_providers"
)

var samlProviderColumns = `[[id]], [[enabled]], [[issuer]], [[login_url]], [[certificate_cipher]], [[allow_idp_initiated]],
	[[enforcement]], [[email_attribute]], [[revision]], [[created_at]], [[updated_at]], [[account_creation]]`

const (
	samlRequestColumns    = `[[id]], [[provider_id]], [[relay_state]], [[expires_at]], [[consumed_at]], [[created_at]], [[app_return]], [[app_challenge]]`
	samlAssertionColumns  = `[[id]], [[provider_id]], [[assertion_id]], [[user_id]], [[accepted_at]], [[expires_at]]`
	samlCompletionColumns = `[[id]], [[code_hash]], [[provider_id]], [[user_id]], [[expires_at]], [[consumed_at]], [[created_at]], [[app_challenge]], [[provider_second_factor]]`
)

// samlChildTables are the provider's dependents, each with its columns and
// how it is made again.
var samlChildTables = []struct {
	table   string
	columns string
	create  []string
}{
	{"leafen_saml_requests", samlRequestColumns, []string{
		`CREATE TABLE {{leafen_saml_requests}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[provider_id]] TEXT NOT NULL REFERENCES {{leafen_saml_providers}} ([[id]]) ON DELETE CASCADE,
			[[relay_state]] TEXT NOT NULL,
			[[expires_at]] INTEGER NOT NULL,
			[[consumed_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_at]] INTEGER NOT NULL,
			[[app_return]] TEXT NOT NULL DEFAULT '',
			[[app_challenge]] TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX [[leafen_saml_requests_provider_expiry_idx]] ON {{leafen_saml_requests}} ([[provider_id]], [[expires_at]], [[consumed_at]])`,
	}},
	{"leafen_saml_assertions", samlAssertionColumns, []string{
		`CREATE TABLE {{leafen_saml_assertions}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[provider_id]] TEXT NOT NULL REFERENCES {{leafen_saml_providers}} ([[id]]) ON DELETE CASCADE,
			[[assertion_id]] TEXT NOT NULL,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[accepted_at]] INTEGER NOT NULL,
			[[expires_at]] INTEGER NOT NULL,
			UNIQUE ([[provider_id]], [[assertion_id]])
		)`,
		`CREATE INDEX [[leafen_saml_assertions_provider_accepted_idx]] ON {{leafen_saml_assertions}} ([[provider_id]], [[accepted_at]], [[id]])`,
		`CREATE INDEX [[idx_leafen_saml_assertions_account_cleanup]] ON {{leafen_saml_assertions}} ([[user_id]], [[id]])`,
	}},
	{"leafen_saml_completions", samlCompletionColumns, []string{
		`CREATE TABLE {{leafen_saml_completions}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[code_hash]] TEXT NOT NULL UNIQUE,
			[[provider_id]] TEXT NOT NULL REFERENCES {{leafen_saml_providers}} ([[id]]) ON DELETE CASCADE,
			[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[expires_at]] INTEGER NOT NULL,
			[[consumed_at]] INTEGER NOT NULL DEFAULT 0,
			[[created_at]] INTEGER NOT NULL,
			[[app_challenge]] TEXT NOT NULL DEFAULT '',
			[[provider_second_factor]] INTEGER NOT NULL DEFAULT 0 CHECK ([[provider_second_factor]] IN (0, 1))
		)`,
		`CREATE INDEX [[leafen_saml_completions_expiry_idx]] ON {{leafen_saml_completions}} ([[expires_at]], [[consumed_at]])`,
		`CREATE INDEX [[idx_leafen_saml_completions_account_cleanup]] ON {{leafen_saml_completions}} ([[user_id]], [[id]])`,
		`CREATE INDEX [[idx_leafen_saml_completions_provider_id_lookup]] ON {{leafen_saml_completions}} ([[provider_id]])`,
	}},
}

func ensureNativeSSOSAMLProvidersSchema(app core.App) error {
	statements := append([]string{}, workspaceSSOArrivalsSchema...)
	statements = append(statements,
		// Each verified domain of the connection lands its newcomers in the
		// workspace its organization linked, while making accounts was on
		// and that workspace is still the organization's.
		`INSERT OR IGNORE INTO {{leafen_workspace_sso_arrivals}} ([[workspace_id]], [[domain]], [[created_at]])
			SELECT [[provider]].[[linked_workspace_id]], [[domain]].[[domain]], [[provider]].[[updated_at]]
			FROM {{leafen_saml_providers}} [[provider]]
			JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[provider]].[[linked_workspace_id]]
				AND [[workspace]].[[organization]] = [[provider]].[[organization_id]]
				AND COALESCE([[workspace]].[[deletion_job_id]], '') = ''
			JOIN {{leafen_server_domains}} [[domain]] ON [[domain]].[[connection_id]] = [[provider]].[[organization_id]]
				AND [[domain]].[[status]] = 'verified'
			WHERE [[provider]].[[account_creation]] = 'automatic' AND [[provider]].[[linked_workspace_id]] != ''`)
	for _, child := range samlChildTables {
		statements = append(statements,
			`CREATE TABLE {{`+child.table+`_moving}} AS SELECT `+child.columns+` FROM {{`+child.table+`}}`,
			`DROP TABLE {{`+child.table+`}}`)
	}
	statements = append(statements,
		`CREATE TABLE {{leafen_saml_providers_next}} (
			[[id]] TEXT PRIMARY KEY NOT NULL,
			[[connection_id]] TEXT NOT NULL UNIQUE REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
			[[enabled]] INTEGER NOT NULL CHECK ([[enabled]] IN (0, 1)),
			[[issuer]] TEXT NOT NULL UNIQUE,
			[[login_url]] TEXT NOT NULL,
			[[certificate_cipher]] TEXT NOT NULL,
			[[allow_idp_initiated]] INTEGER NOT NULL CHECK ([[allow_idp_initiated]] IN (0, 1)),
			[[enforcement]] TEXT NOT NULL CHECK ([[enforcement]] IN (
				'optional', 'required_for_verified_domains', 'required_for_all_members'
			)),
			[[email_attribute]] TEXT NOT NULL,
			[[revision]] INTEGER NOT NULL CHECK ([[revision]] > 0),
			[[created_at]] INTEGER NOT NULL,
			[[updated_at]] INTEGER NOT NULL,
			[[account_creation]] TEXT NOT NULL DEFAULT 'automatic' CHECK ([[account_creation]] IN ('automatic', 'off'))
		)`,
		// The connection 946 made of each provider's organization has its id.
		`INSERT INTO {{leafen_saml_providers_next}} ([[rowid]], [[connection_id]], `+samlProviderColumns+`)
			SELECT [[rowid]], [[organization_id]], `+samlProviderColumns+` FROM {{leafen_saml_providers}}`,
		`DROP TABLE {{leafen_saml_providers}}`,
		`ALTER TABLE {{leafen_saml_providers_next}} RENAME TO {{leafen_saml_providers}}`,
		`CREATE INDEX [[leafen_saml_providers_enabled_issuer_idx]] ON {{leafen_saml_providers}} ([[enabled]], [[issuer]])`,
		`CREATE INDEX [[idx_leafen_saml_providers_secret_cipher_presence]] ON {{leafen_saml_providers}} ([[certificate_cipher]])
			WHERE [[certificate_cipher]] <> ''`,
	)
	for _, child := range samlChildTables {
		statements = append(statements, child.create...)
		statements = append(statements,
			`INSERT INTO {{`+child.table+`}} (`+child.columns+`) SELECT `+child.columns+` FROM {{`+child.table+`_moving}}`,
			`DROP TABLE {{`+child.table+`_moving}}`)
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, workspaceSSOArrivalsTable); err != nil {
		return err
	}
	return validateNativeSSOSAMLProvidersSchema(app)
}

func validateNativeSSOSAMLProvidersSchema(app core.App) error {
	if err := requireTableColumns(app, "leafen_saml_providers", []string{"id", "connection_id", "enabled", "issuer", "account_creation"}); err != nil {
		return err
	}
	if err := requireTableColumns(app, workspaceSSOArrivalsTable, []string{"workspace_id", "domain", "created_at"}); err != nil {
		return err
	}
	var left int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_saml_providers')
		WHERE [[name]] IN ('organization_id', 'linked_workspace_id')`).Row(&left); err != nil {
		return err
	}
	if left != 0 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	for _, child := range samlChildTables {
		if !app.HasTable(child.table) || app.HasTable(child.table+"_moving") {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
