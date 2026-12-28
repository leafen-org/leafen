package app

import (
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// 1014: what the services' accounts are read from keeps one number that
// changes with them (serviceAccountsVersion). The messenger asks for it
// every five seconds to follow the company's groups, and the directory with
// each change it looks for; it summed and counted every account, address,
// membership and group place for it, each time, the work growing with the
// server's people. Each of those tables now moves the number as a row comes,
// changes or goes; what is read is that row.

const serviceAccountsVersionTable = "leafen_service_accounts_version"

// serviceAccountsVersionSource is a table whose rows move the number, and
// what its triggers are named by.
type serviceAccountsVersionSource struct {
	table, name string
	columns     []string
}

// serviceAccountsVersionSources are the tables whose rows move the number,
// each with the columns whose change does: none for any. A company group's
// last sync and a domain's last check change often and tell nothing of the
// accounts.
var serviceAccountsVersionSources = []serviceAccountsVersionSource{
	{"leafen_account_profile_state", "profile_state", []string{"revision"}},
	{"leafen_sso_people", "sso_people", nil},
	{"leafen_company_groups", "company_groups", []string{"connection_id", "source", "display_name", "normalized_name", "external_id",
		"active_generation", "current_payload_hash", "deleted_at", "updated_at"}},
	{"leafen_company_group_members", "company_group_members", nil},
	{"leafen_managed_user_suspensions", "managed_suspensions", nil},
	{"leafen_sso_connection_administrators", "connection_administrators", nil},
	{"leafen_account_emails", "account_emails", nil},
	{"leafen_unproven_account_emails", "unproven_emails", nil},
	{"leafen_workspace_memberships", "workspace_memberships", nil},
	{"leafen_organization_memberships", "organization_memberships", nil},
	{"leafen_server_domains", "server_domains", []string{"domain", "connection_id", "status", "verified_at", "updated_at"}},
}

// serviceAccountsVersionTriggers are the triggers' names with their
// statements; a table that came later has its own from the migration that
// makes it (account_belongings_schema.go).
func serviceAccountsVersionTriggers(sources ...serviceAccountsVersionSource) [][2]string {
	moved := "BEGIN UPDATE `" + serviceAccountsVersionTable + "` SET `revision` = `revision` + 1 WHERE `id` = 1; END"
	triggers := [][2]string{}
	for _, source := range sources {
		for _, change := range []string{"insert", "update", "delete"} {
			name := "leafen_service_accounts_version_" + source.name + "_" + change
			event := strings.ToUpper(change)
			if change == "update" && len(source.columns) > 0 {
				event += " OF `" + strings.Join(source.columns, "`, `") + "`"
			}
			triggers = append(triggers, [2]string{name, fmt.Sprintf("CREATE TRIGGER IF NOT EXISTS `%s` AFTER %s ON `%s` %s", name, event, source.table, moved)})
		}
	}
	return triggers
}

func ensureNativeServiceAccountsVersionSchema(app core.App) error {
	statements := []string{
		"CREATE TABLE IF NOT EXISTS `" + serviceAccountsVersionTable + "` (\n" +
			"\t\t\t`id` INTEGER PRIMARY KEY NOT NULL CHECK (`id` = 1),\n" +
			"\t\t\t`revision` INTEGER NOT NULL DEFAULT 0 CHECK (`revision` >= 0)\n" +
			"\t\t)",
		"INSERT OR IGNORE INTO `" + serviceAccountsVersionTable + "` (`id`, `revision`) VALUES (1, 0)",
	}
	for _, trigger := range serviceAccountsVersionTriggers(serviceAccountsVersionSources...) {
		statements = append(statements, trigger[1])
	}
	for _, statement := range statements {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeServiceAccountsVersionSchema(app)
}

func validateNativeServiceAccountsVersionSchema(app core.App) error {
	var rows int
	if err := app.DB().NewQuery("SELECT COUNT(*) FROM `" + serviceAccountsVersionTable + "` WHERE `id` = 1").Row(&rows); err != nil {
		return err
	}
	names := []string{}
	for _, trigger := range serviceAccountsVersionTriggers(serviceAccountsVersionSources...) {
		names = append(names, "'"+trigger[0]+"'")
	}
	var triggers int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM sqlite_master WHERE [[type]] = 'trigger' AND [[name]] IN (` + strings.Join(names, ", ") + `)`).
		Row(&triggers); err != nil {
		return err
	}
	if rows != 1 || triggers != len(names) {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": the services' accounts version is missing")
	}
	return nil
}
