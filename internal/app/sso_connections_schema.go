package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Sign-in belongs to the server, not to an organization: the server holds
// its SSO connections — each a SAML setting, the domains it signs in and a
// SCIM directory — one list of verified domains, which an SSO connection and
// later the server's mail share, and the company groups a directory sends.
// A connection points at no app's organization: someone who first comes in
// through it gets an account on the server and nothing more, and each app
// lets them in by its own ways — the documents by an invitation, a join
// link, an allowed email domain or the workspace their organization names
// for a verified domain's people who first sign in with single sign-on
// (sso_arrivals.go), which makes them a member of its organization as a
// workspace's member always is.
//
// Four migrations move what organizations held: 946 makes the connections,
// one for each organization that held any of it, under that organization's
// own id, so every row moved later keeps its key, a provider's sign-in
// address and a directory's tokens work as before; and it moves the domains
// to the server's list, one owner each. Two organizations that verified the
// same domain leave it to one connection — the one whose single sign-on
// was already used for it, else the first verified — and each connection
// keeps a notice of what was decided, which its administrators read.

const (
	ssoConnectionsTable              = "leafen_sso_connections"
	serverDomainsTable               = "leafen_server_domains"
	ssoConnectionAdministratorsTable = "leafen_sso_connection_administrators"
	ssoConnectionNoticesTable        = "leafen_sso_connection_notices"

	nativeSSOConnectionsVersion = 946
	nativeSSOConnectionsName    = "native_sso_connections"
)

// ssoConnectionsSchema makes the server's sign-in tables.
var ssoConnectionsSchema = []string{
	`CREATE TABLE {{leafen_sso_connections}} (
		[[id]] TEXT PRIMARY KEY NOT NULL CHECK (length([[id]]) BETWEEN 1 AND 64),
		[[name]] TEXT NOT NULL CHECK (length(trim([[name]])) BETWEEN 1 AND 100),
		[[revision]] INTEGER NOT NULL DEFAULT 1 CHECK ([[revision]] > 0),
		[[created_by]] TEXT NOT NULL DEFAULT '',
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
		[[updated_at]] INTEGER NOT NULL CHECK ([[updated_at]] >= [[created_at]])
	)`,
	`CREATE TABLE {{leafen_server_domains}} (
		[[domain]] TEXT PRIMARY KEY NOT NULL CHECK (length([[domain]]) BETWEEN 1 AND 253),
		[[connection_id]] TEXT NOT NULL DEFAULT '',
		[[status]] TEXT NOT NULL CHECK ([[status]] IN ('pending', 'verified')),
		[[challenge]] TEXT NOT NULL,
		[[verified_at]] INTEGER NOT NULL DEFAULT 0,
		[[created_at]] INTEGER NOT NULL,
		[[updated_at]] INTEGER NOT NULL,
		[[verification_checked_at]] INTEGER NOT NULL DEFAULT 0,
		[[verification_error_code]] TEXT NOT NULL DEFAULT ''
			CHECK ([[verification_error_code]] IN ('', 'record_missing', 'record_mismatch', 'lookup_failed')),
		[[verification_found]] TEXT NOT NULL DEFAULT '' CHECK (length([[verification_found]]) <= 255)
	)`,
	`CREATE INDEX [[idx_leafen_server_domains_connection]] ON {{leafen_server_domains}} ([[connection_id]], [[status]], [[domain]])`,
	// A connection that goes leaves its domains on the list, verified still,
	// with no connection.
	`CREATE TRIGGER [[leafen_sso_connection_gone_domains]] AFTER DELETE ON {{leafen_sso_connections}}
		BEGIN UPDATE {{leafen_server_domains}} SET [[connection_id]] = '' WHERE [[connection_id]] = OLD.[[id]]; END`,
	`CREATE TABLE {{leafen_sso_connection_administrators}} (
		[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
		[[user_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
		[[created_by]] TEXT NOT NULL DEFAULT '',
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
		PRIMARY KEY ([[connection_id]], [[user_id]])
	)`,
	`CREATE INDEX [[idx_leafen_sso_connection_administrators_user]] ON {{leafen_sso_connection_administrators}} ([[user_id]], [[connection_id]])`,
	`CREATE TABLE {{leafen_sso_connection_notices}} (
		[[id]] TEXT PRIMARY KEY NOT NULL,
		[[connection_id]] TEXT NOT NULL REFERENCES {{leafen_sso_connections}} ([[id]]) ON DELETE CASCADE,
		[[kind]] TEXT NOT NULL CHECK ([[kind]] IN ('domain_kept', 'domain_dropped')),
		[[domain]] TEXT NOT NULL,
		[[other_name]] TEXT NOT NULL DEFAULT '',
		[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0),
		[[dismissed_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[dismissed_at]] >= 0)
	)`,
	`CREATE INDEX [[idx_leafen_sso_connection_notices_connection]] ON {{leafen_sso_connection_notices}} ([[connection_id]], [[dismissed_at]], [[created_at]])`,
}

// ssoConnectionOrganizationsSQL lists the organizations that held a part of
// sign-in, each to become a connection under its own id.
const ssoConnectionOrganizationsSQL = `SELECT [[id]], [[name]], [[created]] FROM {{leafen_organizations}} WHERE [[id]] IN (
	SELECT [[organization_id]] FROM {{leafen_organization_domains}}
	UNION SELECT [[organization_id]] FROM {{leafen_saml_providers}}
	UNION SELECT [[organization_id]] FROM {{leafen_scim_settings}}
	UNION SELECT [[organization_id]] FROM {{leafen_scim_tokens}}
	UNION SELECT [[organization_id]] FROM {{leafen_scim_groups}}
	UNION SELECT [[organization_id]] FROM {{leafen_scim_operations}}
	UNION SELECT [[organization_id]] FROM {{leafen_scim_list_access_state}}
	UNION SELECT [[organization_id]] FROM {{leafen_organization_managed_user_policies}}
	UNION SELECT [[organization_id]] FROM {{leafen_organization_user_suspensions}}
	UNION SELECT [[organization_id]] FROM {{leafen_managed_user_notices}}
	UNION SELECT [[organization]] FROM {{leafen_organization_memberships}} WHERE [[scim_managed]] = 1
) ORDER BY [[id]]`

func ensureNativeSSOConnectionsSchema(app core.App) error {
	for _, statement := range ssoConnectionsSchema {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	organizations := []struct {
		ID      string `db:"id"`
		Name    string `db:"name"`
		Created string `db:"created"`
	}{}
	if err := app.DB().NewQuery(ssoConnectionOrganizationsSQL).All(&organizations); err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	for _, organization := range organizations {
		name := strings.TrimSpace(organization.Name)
		if name == "" {
			name = organization.ID
		}
		if len([]rune(name)) > 100 {
			name = string([]rune(name)[:100])
		}
		if _, err := app.DB().Insert(ssoConnectionsTable, dbx.Params{
			"id": organization.ID, "name": name, "revision": 1, "created_by": "",
			"created_at": now, "updated_at": now,
		}).Execute(); err != nil {
			return err
		}
	}
	if err := moveOrganizationDomainsToServer(app, now); err != nil {
		return err
	}
	for _, table := range []string{"leafen_organization_domains", "leafen_saml_domains"} {
		if err := dropRetiredTable(app, table); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, ssoConnectionsTable, serverDomainsTable,
		ssoConnectionAdministratorsTable, ssoConnectionNoticesTable); err != nil {
		return err
	}
	return validateNativeSSOConnectionsSchema(app)
}

// moveOrganizationDomainsToServer gives each domain one row on the server's
// list, under the connection of the organization that keeps it: a verified
// claim before a pending one; among verified ones, that of an organization
// whose single sign-on was on, as sign-in by that domain found it before;
// then the organization first by id, as that search took it.
func moveOrganizationDomainsToServer(app core.App, now int64) error {
	claims := []struct {
		Domain         string `db:"domain"`
		OrganizationID string `db:"organization_id"`
		Name           string `db:"name"`
		Status         string `db:"status"`
		Challenge      string `db:"challenge"`
		VerifiedAt     int64  `db:"verified_at"`
		CreatedAt      int64  `db:"created_at"`
		UpdatedAt      int64  `db:"updated_at"`
		CheckedAt      int64  `db:"verification_checked_at"`
		CheckCode      string `db:"verification_error_code"`
		CheckFound     string `db:"verification_found"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[d]].[[domain]], [[d]].[[organization_id]], COALESCE([[o]].[[name]], '') AS [[name]], [[d]].[[status]],
			[[d]].[[challenge]], [[d]].[[verified_at]], [[d]].[[created_at]], [[d]].[[updated_at]],
			[[d]].[[verification_checked_at]], [[d]].[[verification_error_code]], [[d]].[[verification_found]]
		FROM {{leafen_organization_domains}} [[d]]
		LEFT JOIN {{leafen_organizations}} [[o]] ON [[o]].[[id]] = [[d]].[[organization_id]]
		ORDER BY [[d]].[[domain]],
			([[d]].[[status]] = 'verified') DESC,
			EXISTS (SELECT 1 FROM {{leafen_saml_providers}} [[p]]
				WHERE [[p]].[[organization_id]] = [[d]].[[organization_id]] AND [[p]].[[enabled]] = 1) DESC,
			[[d]].[[organization_id]]
	`).All(&claims); err != nil {
		return err
	}
	kept := map[string]int{}
	for index, claim := range claims {
		first, taken := kept[claim.Domain]
		if !taken {
			kept[claim.Domain] = index
			if _, err := app.DB().Insert(serverDomainsTable, dbx.Params{
				"domain": claim.Domain, "connection_id": claim.OrganizationID, "status": claim.Status,
				"challenge": claim.Challenge, "verified_at": claim.VerifiedAt, "created_at": claim.CreatedAt,
				"updated_at": claim.UpdatedAt, "verification_checked_at": claim.CheckedAt,
				"verification_error_code": claim.CheckCode, "verification_found": claim.CheckFound,
			}).Execute(); err != nil {
				return err
			}
			continue
		}
		keeper := claims[first]
		for _, notice := range []struct{ connection, kind, other string }{
			{keeper.OrganizationID, ssoNoticeKindDomainKept, claim.Name},
			{claim.OrganizationID, ssoNoticeKindDomainDropped, keeper.Name},
		} {
			if _, err := app.DB().Insert(ssoConnectionNoticesTable, dbx.Params{
				"id": core.GenerateDefaultRandomId(), "connection_id": notice.connection, "kind": notice.kind,
				"domain": claim.Domain, "other_name": notice.other, "created_at": now, "dismissed_at": 0,
			}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateNativeSSOConnectionsSchema(app core.App) error {
	for table, columns := range map[string][]string{
		ssoConnectionsTable:              {"id", "name", "revision", "created_by", "created_at", "updated_at"},
		serverDomainsTable:               {"domain", "connection_id", "status", "challenge", "verified_at", "verification_checked_at", "verification_error_code", "verification_found"},
		ssoConnectionAdministratorsTable: {"connection_id", "user_id", "created_by", "created_at"},
		ssoConnectionNoticesTable:        {"id", "connection_id", "kind", "domain", "other_name", "created_at", "dismissed_at"},
	} {
		if err := requireTableColumns(app, table, columns); err != nil {
			return err
		}
	}
	for _, table := range []string{"leafen_organization_domains", "leafen_saml_domains"} {
		if err := validateRetiredTableDropped(app, table); err != nil {
			return err
		}
	}
	return nil
}

// requireTableColumns checks a table is there with at least the columns named.
func requireTableColumns(app core.App, table string, columns []string) error {
	if !app.HasTable(table) {
		return fmt.Errorf("schema: table %s is missing", table)
	}
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[name]] FROM pragma_table_info({:table})`).
		Bind(dbx.Params{"table": table}).Column(&held); err != nil {
		return err
	}
	have := map[string]bool{}
	for _, column := range held {
		have[column] = true
	}
	for _, column := range columns {
		if !have[column] {
			return errors.New(errorCodeSchemaMigrationHistoryInvalid)
		}
	}
	return nil
}
