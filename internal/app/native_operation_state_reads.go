package app

// Where an operation that sets a state reads it back, when that read is
// another operation's — in another group, or under a name that doesn't say
// so (2026-11-26, the wider scorecard: turning strict app mode on, an agent
// looked for GET /admin/apps/strict and GET /admin/apps/settings, which
// aren't operations; strict mode is read in GET /admin/apps). The operations
// list gives the note beside the operation, after any it has
// (agent_secret_notes.go, backup_progress.go — earlier files by name).

func init() {
	const appsRead = "Read it back in GET /admin/apps"
	const backupsRead = "Read it back in GET /admin/backups/schedule"
	for id, note := range map[string]string{
		"GET /admin/apps": "Beside the installed apps it reads the server's app settings an administrator sets: " +
			"tenancies[] (each organization's key, with strict — strict app mode — and overseen — oversight), " +
			"and settings (strictNetwork: strict mode for every app on the server, homeScreenAppsOff, unsignedAppsOff, maxPackageBytes, " +
			"autoUpdateOff: new versions of the apps, games and page plugins from Leafen's own list come by themselves unless it is true — " +
			"one that asks for more, or changes data in people's pages, waits for an administrator either way); " +
			"PUT /admin/apps/strict, /oversight and /settings change them.",
		"PUT /admin/apps/strict": appsRead + ": tenancies[].strict, one organization's strict mode, by its key (tenancies[].key, org: and its ID). " +
			"Strict mode for every app on the server at once is settings.strictNetwork, changed with PUT /admin/apps/settings.",
		"PUT /admin/apps/oversight": appsRead + ": tenancies[].overseen, by the organization's key (tenancies[].key).",
		"PUT /admin/apps/settings": appsRead + " (settings). It takes the settings whole: send all of them as read there, " +
			"with what you change — strictNetwork true puts every app on the server under strict mode, autoUpdateOff true keeps every app " +
			"at its version until an administrator updates it, and false, or leaving it out, has the ones from Leafen's list update themselves.",
		"POST /admin/apps/updates/check": "It reads the lists of apps again, once however many ask within seconds, has the apps that update themselves do so, " +
			"and answers what is left as GET /admin/apps/catalogs does: apps[] with installedVersion, installedChange \"update\" where version is newer, and " +
			"selfUpdate — \"comes\" by itself, \"off\" where the server's own updates are, or why it waits for an administrator (asks_more, page_data, " +
			"others_use, went_back, elsewhere: not installed from Leafen's own list, needs_leafen, failed …). catalogs[].lastError says why a list couldn't be read. " +
			"Install an app's newer version with platform-admin-install-app and its id, which asks the administrator; a page plugin's with " +
			"POST /admin/apps/catalogs/{catalogId}/apps/{appId}/fetch, then POST /admin/apps/installs.",
		"POST /admin/server-version/update":      "Read it back in GET /admin/server-version (update: state, version), or with the MCP tool leafen_server_version — after a restart, the version it runs.",
		"PUT /admin/backups/replication":         backupsRead + " (replication: enabled, state, lastSyncAt).",
		"PUT /admin/backups/protection/password": backupsRead + " (protection: password, code, opened). A password there was stops opening the backups, so changing one asks its person first and setting the first one doesn't; a backup place that doesn't take the new one leaves it as it was.",
		"POST /admin/backups/protection/code": "Send whenKept true: the code answered opens nothing yet, and the one there was goes on opening the backups, " +
			"until POST /admin/backups/protection/code/keep says it is kept. Without it the new code opens them at once, beside the ones there were.",
		"POST /admin/backups/protection/code/keep": "Send codeReceipt as POST /admin/backups/protection/code answered it, once the code is kept somewhere other than this server: " +
			"only then does it open the backups, and the one before stops. A backup place that doesn't take it leaves the one before as it was. " +
			backupsRead + " (protection: code, codeMadeAt).",
		"PUT /admin/backups/standby/auto": backupsRead + " (standby.autoTakeover), or with the MCP tool leafen_standby.",
		"PUT /admin/backups/standby/join": backupsRead + " (standby: role, peerOrigin), or with the MCP tool leafen_standby.",
		"PUT /organizations/{organizationId}/storage-policy": "Read it back in GET /organizations: each organization's storageLimitBytes " +
			"(null for none) and policyVersion, which expectedPolicyVersion here names.",
	} {
		shape := nativeOperationShape(id)
		if held := nativeOperationNotes[shape]; held != "" {
			note = held + " " + note
		}
		nativeOperationNotes[shape] = note
	}
}
