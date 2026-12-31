package app

import "strings"

// Where an operation's revision is read, for an operation whose revision no
// read at its own address gives (2026-12-02, the week's human simulation:
// agents sent a teamspace list's snapshotRevision to set_defaults, guessed an
// ownership transfer's basePermissionCursor, sent a page's revision for a
// wiki change and looked for GET /workspaces/{workspaceId}, which isn't an
// operation, for a workspace's settings revision). The operations list gives
// the note beside the operation, after any it has; one whose revision a GET
// at its own address or the one above reads needs none. A refusal for a
// revision that moved says the same words (revisionMovedMessage).

// Where the revisions are read that refusals name too.
const (
	revisionReadOwnerTransfer = "basePermissionCursor is the workspace's permission cursor: authorityRevision as GET /workspaces/{workspaceId}/members reads it, " +
		"or workspaces[].permissionCursor in GET /bootstrap"
	revisionReadPageFavorite     = "expectedRevision is the favorite's revision as GET /bootstrap reads it (pageFavorites[].revision; 0 for a page never made a favorite)"
	revisionReadDatabaseFavorite = "expectedRevision is the favorite's revision as GET /bootstrap reads it (databaseFavorites[].revision; 0 for a database never made a favorite)"
	revisionReadAdminReport      = "expectedRevision is the report's revision as GET /admin/reports/current reads it (report.revision; 0 before the first)"
	revisionReadAdminAccount     = "expectedRevision is the account's revision as GET /admin/accounts lists it (items[].revision)"
	revisionReadAdminCleanup     = "expectedRevision is the cleanup's revision as GET /admin/accounts/{accountId}/cleanup/{jobId} reads it (revision)"
	revisionReadOrganization     = "expectedRevision is the organization's settings revision as GET /organizations/{organizationId}/settings-snapshot reads it (organization.revision)"
	revisionReadAutomation       = "expectedRevision is the automation's revision as GET /pages/{pageId}/databases/{databaseId}/automations lists it (items[].revision)"
	revisionReadDependency       = "expectedRevision is the timeline's dependency revision: timelineDependency.revision on a timeline view of the data source, " +
		"as GET /pages/{pageId}/content-graph reads it (0 while it has none)"
)

// revisionMovedMessage refuses a change whose revision moved since it was
// read: what changed (lead), and where the revision is read again — as the
// other revision refusals say it (2026-12-02: an agent guessed an ownership
// transfer's basePermissionCursor and was told only to check again).
func revisionMovedMessage(lead, read string) string {
	return lead + ": " + read + ". Read it again now, then send the change."
}

// revisionMovedReadMessage is revisionMovedMessage for a read sent with the
// revision it reads at (a timeline's dependencies).
func revisionMovedReadMessage(lead, read string) string {
	return lead + ": " + read + ". Read it again now, then send this read with it."
}

// pagesMovedMessage refuses a list's next page when what it lists changed
// since its first page: what changed (lead), where it is read again from the
// top (first), and what the next pages go on with (next).
func pagesMovedMessage(lead, first, next string) string {
	return lead + ": read again from the first page (" + first + "), then go on with the " + next + " that gives."
}

func init() {
	const adminAccounts = revisionReadAdminAccount + "."
	const pageFavorite = revisionReadPageFavorite + "."
	const sharing = "expectedRevision is the page's sharing settings' revision as GET /pages/{pageId}/public-mutations reads it (state.revision)."
	const suggestion = "expectedRevision is the suggestion's revision as the page's comments list reads it " +
		"(GET /pages/{pageId}/comments, or GET /database-rows/{rowId}/comments for a row's)."
	const automation = revisionReadAutomation + "."
	const dependency = revisionReadDependency + ", or dependencyRevision in an earlier answer of these two."
	const fileVersion = "baseVersion is the file's version as the MCP tools give it (base_version in leafen_get_file, or notion-fetch's file_versions); " +
		"from an MCP connection leafen_replace_file does the same."
	for id, note := range map[string]string{
		"PATCH /workspaces/{workspaceId}": "baseRevision is the workspace's settingsRevision as GET /bootstrap reads it " +
			"(workspaces[]); send 0 where it isn't there, as it isn't before the settings were ever changed.",
		"POST /workspaces/{workspaceId}/owner-transfer": revisionReadOwnerTransfer + ".",
		"GET /bootstrap": "workspaces[].permissionCursor is each workspace's permission cursor, which every member, teamspace and permission change moves " +
			"(an ownership transfer's basePermissionCursor); teamspaceRevision is its old name, the same number, not a teamspace's revision " +
			"(teamspace.revision in GET /workspaces/{workspaceId}/teamspaces/{teamspaceId}).",
		"POST /workspaces/{workspaceId}/teamspace-mutations": "expectedRevision is 0 to create a teamspace; the teamspace's revision for a change of one " +
			"(teamspace.revision in GET /workspaces/{workspaceId}/teamspaces/{teamspaceId}, or teamspaces[].revision in GET /workspaces/{workspaceId}/teamspaces); " +
			"for set_defaults and update_settings, the workspace's teamspace settings' revision (settings.revision in GET /workspaces/{workspaceId}/teamspaces), " +
			"not the list's snapshotRevision.",
		"POST /pages/{pageId}/wiki-mutations": "expectedRevision is the page's wikiRevision as GET /pages/{pageId} reads it " +
			"(send 0 where it isn't there, as it isn't before the page was ever a wiki), not its revision or cursor.",
		"POST /organizations/{organizationId}/settings-mutations": revisionReadOrganization + ".",
		"POST /admin/reports":                                                            revisionReadAdminReport + ".",
		"PUT /admin/accounts/{accountId}/administrator":                                  adminAccounts,
		"PUT /admin/accounts/{accountId}/owner":                                          adminAccounts,
		"PATCH /admin/accounts/{accountId}/state":                                        adminAccounts,
		"DELETE /admin/accounts/{accountId}/two-step":                                    adminAccounts,
		"POST /admin/accounts/{accountId}/cleanup":                                       adminAccounts,
		"POST /admin/accounts/{accountId}/sessions/revoke":                               adminAccounts,
		"POST /admin/accounts/{accountId}/sessions/{sessionId}/revoke":                   adminAccounts,
		"PUT /pages/{pageId}/favorite":                                                   pageFavorite,
		"PUT /database-containers/{containerId}/favorite":                                revisionReadDatabaseFavorite + ".",
		"POST /pages/{pageId}/agent-grant-scope":                                         sharing,
		"POST /pages/{pageId}/share-inheritance":                                         sharing,
		"POST /pages/{pageId}/suggestions/{commentId}/resolve":                           suggestion,
		"POST /database-rows/{rowId}/suggestions/{commentId}/resolve":                    suggestion,
		"POST /pages/{pageId}/databases/{databaseId}/automations/{automationId}/enabled": automation,
		"POST /pages/{pageId}/databases/{databaseId}/automations/{automationId}/resume":  automation,
		"POST /pages/{pageId}/database-dependency-edges":                                 dependency,
		"POST /pages/{pageId}/database-dependency-graph":                                 dependency,
		"PUT /pages/{pageId}/blocks/{blockId}/file":                                      fileVersion,
		"PUT /pages/{pageId}/properties/{propertyId}/files/{fileId}/file":                fileVersion,
	} {
		shape := nativeOperationShape(id)
		// A refusal for the revision missing says where it is read (api_error_missing_reads.go).
		if field, _, found := strings.Cut(note, " is "); found && !strings.Contains(field, " ") {
			nativeOperationInputRead(id, field, note)
		}
		if held := nativeOperationNotes[shape]; held != "" {
			note = held + " " + note
		}
		nativeOperationNotes[shape] = note
	}
}
