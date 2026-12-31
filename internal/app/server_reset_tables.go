package app

// What a reset keeps of the data (server_reset_start.go): everything else
// starts afresh, as on a new server — a table added later is emptied by a
// reset unless it is named here, which for one of the server's own settings
// means that setting comes back as a new server has it.
//
// The owner's account comes over whole — its email addresses, password,
// passkeys, 2-step verification, linked sign-ins, preferences, photo and
// sign-ins on its devices, so it stays signed in where it was — and so do
// the server's own settings: its number and name, the address it is reached
// at, sign-in and mail, the proxy, the request log, backups and the backup
// files kept in the data folder, the update check, the commercial license
// and the lists of apps and of what else Leafen reviewed. The server audit log keeps its lines of the server's
// settings and the owner's own; the lines of accounts that went go with them.
// Workspaces, pages, files, the services' data, other accounts, the apps
// installed, organizations and their SSO connections, agents' connections and
// every list made from them go.

// serverResetTable is a table a reset keeps: all of its rows, or with
// ownerKey the rows of the owner's account, and with condition only the rows
// it names ($owner standing for the owner's id). beside is another table the
// condition reads, without which, in data from before it, nothing is kept.
type serverResetTable struct {
	table     string
	ownerKey  string
	condition string
	beside    string
}

// serverResetKeptTables are the tables a reset keeps, in the order they come
// over: the account before the rows that name it.
func serverResetKeptTables() []serverResetTable {
	owned := func(table, key string) serverResetTable { return serverResetTable{table: table, ownerKey: key} }
	whole := func(table string) serverResetTable { return serverResetTable{table: table} }
	return []serverResetTable{
		owned("users", "id"),
		owned("_externalAuths", "recordRef"),
		owned("_authOrigins", "recordRef"),
		owned("leafen_account_emails", "user_id"),
		owned("leafen_unproven_account_emails", "user_id"),
		// A password an administrator set for the owner to change comes
		// over only where the owner set it: the one who set it goes.
		{table: "leafen_account_password_state", ownerKey: "owner_id", condition: `"issued_by" = $owner`},
		owned("leafen_account_unknown_passwords", "owner_id"),
		owned(companyMadeAccountsTable, "owner_id"),
		owned(accountBelongingsTable, "user_id"),
		owned("leafen_account_preferences", "owner_id"),
		owned("leafen_account_display_preferences", "owner_id"),
		owned("leafen_person_screen_languages", "owner_id"),
		owned("leafen_account_profile_state", "user_id"),
		owned("leafen_account_photos", "user_id"),
		owned("leafen_passkeys", "user_id"),
		owned("leafen_auth_mfa_factors", "owner_id"),
		owned("leafen_auth_mfa_recovery_codes", "owner_id"),
		owned("leafen_auth_provider_identities", "user_id"),
		owned("leafen_auth_sessions", "owner_id"),
		owned("leafen_switcher_keys", "user_id"),
		owned("leafen_administrators", "user_id"),
		owned("leafen_administrator_account_states", "user_id"),
		owned("leafen_mcp_connection_owner_revisions", "owner_id"),
		owned("leafen_mcp_consent_principal_revisions", "principal_id"),
		whole("leafen_server_settings"),
		// The server's own OIDC logins, which take whoever their provider
		// vouches for, with the SSO connections they are on: how the owner may
		// log in. A company's connection goes with its domains and people.
		{table: ssoConnectionsTable, beside: oidcProvidersTable,
			condition: `"id" IN (SELECT "connection_id" FROM "` + oidcProvidersTable + `" WHERE "people" = '` + oidcPeopleAnyone + `')`},
		{table: oidcProvidersTable, condition: `"people" = '` + oidcPeopleAnyone + `'`},
		whole("leafen_server_identity"),
		whole("leafen_server_tunnel"),
		whole("leafen_server_administrator_addresses"),
		whole("leafen_network_proxy_settings"),
		whole("leafen_request_log_settings"),
		whole("leafen_scheduled_backups"),
		whole("leafen_scheduled_backup_file_hashes"),
		whole("leafen_release_manifest_state"),
		whole("leafen_commercial_license"),
		whole("leafen_app_platform_settings"),
		whole("leafen_app_catalogs"),
		whole("leafen_app_catalog_packages"),
		whole(appCatalogPackagePartsTable),
		whole(sharedListsTable),
		// The backup files the server keeps in its data folder stay with
		// the runs that made them, to download and to expire.
		whole("leafen_administrator_backup_artifacts"),
		{table: "leafen_jobs", condition: `"kind" = '` + administratorBackupJobKind + `'`},
		whole("leafen_server_settings_audit_events"),
		owned("leafen_administrator_settings_audit_events", "administrator_user_id"),
		owned("leafen_administrator_account_audit_events", "target_user_id"),
		owned("leafen_auth_audit_events", "owner_id"),
	}
}
