package app

// Every route a key may change something through, each by its own path: a
// write route no rule names takes a key for all its person's workspaces
// (user_key_unclassified.go) and is named in the server log, so a new one is
// never opened to fewer workspaces by a wider rule. A rule that
// reaches other things — a destination, a source, pages it lists — names the
// body fields or path values that hold them, and each must be in the key's
// workspaces too.
var userKeyWriteRules = []userKeyRule{
	// The key's own person: profile and personal settings.
	userKeyRoute("PATCH", "/account/display-preferences", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("PUT", "/account/language", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("PATCH", "/account/notifications", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("PATCH", "/account/profile", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("PUT", "/account/slack-notifications", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	// The order of the person's workspaces in their menu, kept beside their
	// display preferences (account_workspace_order.go).
	userKeyRoute("PUT", accountWorkspaceOrderPath, userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	// The order of their start screen's places and those they hide (account_start_screen.go).
	userKeyRoute("PATCH", accountStartScreenPath, userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	// An app's relay: the route takes only that app's own token.
	userKeyRoute("POST", "/apps/{installId}/relay", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/apps/{installId}/oauth/{provider}/start", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("DELETE", "/apps/{installId}/oauth/{provider}", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/installed-apps/{installId}/runs/{runId}/pages/{pageId}/undo", userKeyScopeContent, userKeyPlacePageParam, "pageId").neverApps(),
	userKeyRoute("POST", "/apps/{installId}/actions/{action}", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/apps/{installId}/kv", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/apps/{installId}/storage", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/app-storage", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("POST", "/apps/{installId}/rooms/{room}/ticket", userKeyScopeRead, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/apps/{installId}/guest-links", userKeyScopeRead, userKeyPlacePerson, ""),
	// The person's own guest links to an app, by their key, as a page's are
	// made and turned off (app_platform_person_guest_links.go).
	userKeyRoute("POST", "/apps/{installId}/my-guest-links", userKeyScopeStructure, userKeyPlacePerson, "").persons().askedWhereItActs(),
	userKeyRoute("DELETE", "/apps/{installId}/my-guest-links/{linkId}", userKeyScopeStructure, userKeyPlacePerson, "").persons(),
	// A guest reported or blocked by their key, as at the app's screen
	// (app_platform_person_guest_reports.go).
	userKeyRoute("POST", "/apps/{installId}/my-guests/{guestId}/report", userKeyScopeStructure, userKeyPlacePerson, "").persons(),
	userKeyRoute("POST", "/apps/{installId}/guests/{guestId}/report", userKeyScopeRead, userKeyPlacePerson, ""),
	// Server administration.
	userKeyRoute("POST", "/admin/accounts", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/accounts/belongings", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("PUT", "/admin/accounts/{accountId}/administrator", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("PUT", "/admin/accounts/{accountId}/owner", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/accounts/{accountId}/cleanup", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("PATCH", "/admin/accounts/{accountId}/cleanup/{jobId}/assignments", userKeyScopeAdmin, userKeyPlacePerson, ""),
	// Asked only where the account is locked already, whose person logs in again by it (administrator_account_cleanup_begin.go).
	userKeyRoute("POST", "/admin/accounts/{accountId}/cleanup/{jobId}/cancel", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/accounts/{accountId}/cleanup/{jobId}/commit", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/accounts/{accountId}/cleanup/{jobId}/retry", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/accounts/{accountId}/sessions/revoke", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("PATCH", "/admin/accounts/{accountId}/state", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("DELETE", "/admin/accounts/{accountId}/two-step", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/backups", userKeyScopeAdmin, userKeyPlacePerson, ""),
	// A held move's way back: waiting changes nothing; letting it go leaves its data split for good (undo_hold_admin.go).
	userKeyRoute("POST", "/admin/held-undos/{jobId}/wait", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/held-undos/{jobId}/let-go", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	// Asked only for the password that opens the backups replaced or cleared, as on its own route (updateScheduledBackup).
	userKeyRoute("PUT", "/admin/backups/schedule", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("DELETE", "/admin/backups/schedule/restore", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/backups/schedule/restore", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/backups/schedule/restore/undo", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("DELETE", "/admin/backups/schedule/restore/kept/{folder}", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/backups/schedule/restore/service", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/backups/schedule/run", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/backups/{jobId}/cancel", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/backups/{jobId}/retry", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/product-exports", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/admin/reports", userKeyScopeAdmin, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/admin/settings/smtp-test", userKeyScopeAdmin, userKeyPlacePerson, ""),
	// A newer Leafen taken, as the app's band's Restart now: not asked, as the
	// server's updates are the token's switch's (user_key_admin_routes.go).
	userKeyRoute("POST", "/admin/server-version/update", userKeyScopeAdmin, userKeyPlacePerson, ""),
	// Database rows' own pages.
	userKeyRoute("PUT", "/data-sources/{dataSourceId}/properties/{propertyId}/access", userKeyScopeAdmin, userKeyPlaceDataSourceParam, "dataSourceId").askedWhereItActs(),
	userKeyRoute("POST", "/data-sources/{dataSourceId}/properties/{propertyId}/access/preview", userKeyScopeRead, userKeyPlaceDataSourceParam, "dataSourceId"),
	userKeyRoute("POST", "/database-rows/{rowId}/comments", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("DELETE", "/database-rows/{rowId}/comments/{commentId}", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PATCH", "/database-rows/{rowId}/comments/{commentId}", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/comments/{commentId}/reactions", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/comments/{commentId}/restore", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/comments/{commentId}/thread-state", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/notification-preference", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/page/archive", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/page/delete-permanently", userKeyScopeContent, userKeyPlaceRowParam, "rowId").askedWhereItActs(),
	userKeyRoute("POST", "/database-rows/{rowId}/page/duplicate", userKeyScopeContent, userKeyPlaceRowParam, "rowId").reaching("targetDataSourceId", "targetPageId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/page/favorite", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/page/lock", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/page/lock/me", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/page/move", userKeyScopeContent, userKeyPlaceRowParam, "rowId").reaching("targetDataSourceId", "targetPageId").askedWhereItOpens(),
	userKeyRoute("POST", "/database-rows/{rowId}/page/permissions", userKeyScopeStructure, userKeyPlaceRowParam, "rowId").askedWhereItActs(),
	userKeyRoute("PUT", "/database-rows/{rowId}/page/presentation", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/page/restore", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/page/trash", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/page/values", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/pages/{pageId}/database-row-values", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/database-rows/{rowId}/suggestions", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/suggestions/{commentId}/resolve", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	// Files: an upload names its workspace; a file is found by its own.
	userKeyRoute("POST", "/files", userKeyScopeContent, userKeyPlaceBodyWorkspace, "workspaceId"),
	userKeyRoute("POST", "/files/uploads", userKeyScopeContent, userKeyPlaceBodyWorkspace, "workspaceId"),
	userKeyRoute("POST", "/files/uploads/{uploadId}/complete", userKeyScopeContent, userKeyPlacePerson, ""),
	userKeyRoute("PUT", "/files/uploads/{uploadId}/parts/{partNumber}", userKeyScopeContent, userKeyPlacePerson, ""),
	userKeyRoute("DELETE", "/files/{id}", userKeyScopeContent, userKeyPlaceFileParam, "id"),
	userKeyRoute("POST", "/files/{id}/capability", userKeyScopeRead, userKeyPlaceFileParam, "id").neverApps(),
	// A copy into the person's own drive reads the file where it is and makes
	// a new one in their drive, so it takes a key that writes; the drive is
	// reached as its own routes are (serviceKeyRule), by a key for all its
	// person's workspaces that each one's organization takes.
	userKeyRoute("POST", "/files/{id}/drive-copy", userKeyScopeContent, userKeyPlaceFileParam, "id").inService(),
	userKeyRoute("POST", "/files/{id}/html-frame", userKeyScopeRead, userKeyPlaceFileParam, "id").neverApps(),
	userKeyRoute("PUT", "/files/{id}/poster", userKeyScopeContent, userKeyPlaceFileParam, "id"),
	// Forms: configuring one names its page and needs structure; reading,
	// answering one, sending its files and keeping it as a favorite name the
	// form by its token, which holds the call to the form's workspace as a
	// person filling it in on screen is (user_key_forms.go).
	userKeyRoute("POST", "/forms", userKeyScopeStructure, userKeyPlaceForm, "").reaching("dataSourceId").byAction(map[string]userKeyScope{
		formActionDefinition: userKeyScopeRead, formActionOptions: userKeyScopeRead,
		formActionSubmit: userKeyScopeContent, formActionResponseCopy: userKeyScopeContent,
	}),
	userKeyRoute("POST", "/forms/files", userKeyScopeContent, userKeyPlaceForm, ""),
	userKeyRoute("POST", "/forms/places/search", userKeyScopeRead, userKeyPlaceForm, ""),
	userKeyRoute("POST", "/forms/files/uploads", userKeyScopeContent, userKeyPlaceForm, ""),
	userKeyRoute("PUT", "/forms/files/uploads/{uploadId}/parts/{partNumber}", userKeyScopeContent, userKeyPlaceForm, ""),
	userKeyRoute("POST", "/forms/files/uploads/{uploadId}/complete", userKeyScopeContent, userKeyPlaceForm, ""),
	userKeyRoute("PUT", "/form-favorites", userKeyScopeContent, userKeyPlaceForm, ""),
	// Durable work, named by its page or found by its job.
	userKeyRoute("POST", "/jobs", userKeyScopeContent, userKeyPlaceBodyPage, "pageId"),
	userKeyRoute("POST", "/jobs/{id}/cancel", userKeyScopeContent, userKeyPlaceJobParam, "id"),
	userKeyRoute("POST", "/jobs/{id}/retry", userKeyScopeContent, userKeyPlaceJobParam, "id"),
	// Organizations: their administration, irreversible parts confirmed; their
	// safeguards are asked every time (user_key_admin_routes.go).
	userKeyRoute("POST", "/organizations/{organizationId}/audit-exports", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId"),
	userKeyRoute("POST", "/organizations/{organizationId}/discovery-exports", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId").askedWhereItActs().reaching("workspaceIds"),
	userKeyRoute("POST", "/organizations/{organizationId}/file-usage-report", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId"),
	userKeyRoute("POST", "/organizations/{organizationId}/legal-holds", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId").reaching("workspaceIds", "pageIds"),
	userKeyRoute("POST", "/organizations/{organizationId}/settings-mutations", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId").
		confirmedFor("group_delete", "member_remove", "owner_transfer", "feed_retention", "analytics_retention").askedWhereItActs(),
	userKeyRoute("PUT", "/organizations/{organizationId}/storage-policy", userKeyScopeAdmin, userKeyPlaceOrganizationParam, "organizationId").askedWhereItActs(),
	// Page analytics name their workspace or page in the body.
	userKeyRoute("POST", "/page-analytics", userKeyScopeRead, userKeyPlacePerson, "").reaching("workspaceId", "pageId", "rowId"),
	// Pages and their databases.
	userKeyRoute("POST", "/pages", userKeyScopeContent, userKeyPlaceBodyWorkspace, "workspaceId").reaching("parentId", "teamspaceId"),
	userKeyRoute("PATCH", "/pages/{id}", userKeyScopeContent, userKeyPlacePageParam, "id"),
	userKeyRoute("POST", "/pages/{id}/content-graph/mutations", userKeyScopeContent, userKeyPlacePageParam, "id").operations(),
	userKeyRoute("POST", "/pages/{pageId}/database-starter", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{id}/link-targets", userKeyScopeRead, userKeyPlacePageParam, "id"),
	userKeyRoute("POST", "/pages/{id}/copy-mentions", userKeyScopeRead, userKeyPlacePageParam, "id"),
	userKeyRoute("POST", copiedStepsPath, userKeyScopeRead, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{id}/lock/me", userKeyScopeContent, userKeyPlacePageParam, "id"),
	userKeyRoute("PATCH", "/pages/{id}/metadata", userKeyScopeContent, userKeyPlacePageParam, "id").reaching("parentId", "teamspaceId").askedWhereItOpens(),
	userKeyRoute("PUT", "/pages/{id}/notification-preference", userKeyScopeContent, userKeyPlacePageParam, "id"),
	userKeyRoute("PUT", "/pages/{id}/databases/{containerId}/notification-preference", userKeyScopeContent, userKeyPlacePageParam, "id").reachingPath("containerId"),
	userKeyRoute("POST", "/pages/{id}/synced-blocks/{blockId}/unsync", userKeyScopeContent, userKeyPlacePageParam, "id"),
	userKeyRoute("POST", "/pages/{pageId}/buttons/{blockId}/execute", userKeyScopeContent, userKeyPlacePageParam, "pageId").neverApps(),
	userKeyRoute("POST", "/pages/{pageId}/comment-deletions/{jobId}", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/comments", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("DELETE", "/pages/{pageId}/comments/{commentId}", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PATCH", "/pages/{pageId}/comments/{commentId}", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/comments/{commentId}/attachments/{fileId}/add-to-page", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/comments/{commentId}/reactions", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/comments/{commentId}/restore", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/comments/{commentId}/thread-state", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/data-sources/{dataSourceId}/move", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reaching("databaseId", "pageId").reachingPath("dataSourceId").askedWhereItOpens(),
	userKeyRoute("POST", "/pages/{pageId}/data-sources/{dataSourceId}/move-back", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reaching("databaseId", "fromDatabaseId").reachingPath("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/data-sources/{dataSourceId}/trash", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reachingPath("dataSourceId"),
	userKeyRoute("PUT", "/pages/{pageId}/data-sources/{dataSourceId}/page-layout", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reachingPath("dataSourceId"),
	userKeyRoute("DELETE", "/pages/{pageId}/data-sources/{dataSourceId}/page-layout", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reachingPath("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/database-dependency-edges", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reaching("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/database-dependency-graph", userKeyScopeRead, userKeyPlacePageParam, "pageId").reaching("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/database-mutations", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reaching("targetId"),
	userKeyRoute("POST", "/pages/{pageId}/database-properties/{propertyId}/conversion/restore", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/database-properties/{propertyId}/delete-permanently", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/database-properties/{propertyId}/restore", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/database-properties/{propertyId}/trash", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/database-query", userKeyScopeRead, userKeyPlacePageParam, "pageId").reaching("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/database-row", userKeyScopeContent, userKeyPlacePageParam, "pageId").reaching("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/database-views/{viewId}/shown", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/databases/{blockId}/verification", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{dataSourceId}/sprints", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{dataSourceId}/toolbar-config/mutations", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{dataSourceId}/toolbar-config/template-rows", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{databaseId}/automations", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("DELETE", "/pages/{pageId}/databases/{databaseId}/automations/{automationId}", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PATCH", "/pages/{pageId}/databases/{databaseId}/automations/{automationId}", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{databaseId}/automations/{automationId}/enabled", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{databaseId}/automations/{automationId}/resume", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/databases/{databaseId}/rows/{rowId}/buttons/{propertyId}/execute", userKeyScopeContent, userKeyPlacePageParam, "pageId").neverApps(),
	userKeyRoute("POST", "/pages/{pageId}/duplicate", userKeyScopeContent, userKeyPlacePageParam, "pageId").reaching("destinationParentId", "destinationWorkspaceId", "destinationTeamspaceId", "destinationDataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/workspace-move", userKeyScopeContent, userKeyPlacePageParam, "pageId").opensToMore().reaching("destinationParentId", "destinationWorkspaceId", "destinationTeamspaceId"),
	userKeyRoute("PUT", "/pages/{pageId}/favorite", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/history-bookmarks", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("DELETE", "/pages/{pageId}/history-bookmarks/{bookmarkId}", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PATCH", "/pages/{pageId}/history-bookmarks/{bookmarkId}", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/history/{versionId}/restore", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/history/{versionId}/revert", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/permanent-delete", userKeyScopeContent, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/public-mutations", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs().reaching("navigationPageIds"),
	userKeyRoute("POST", "/pages/{pageId}/public-mutations/{operationId}/continue", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/share-inheritance", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/leave", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/app-connections", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/agent-grant-scope", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/page-rules", userKeyScopeStructure, userKeyPlacePageParam, "pageId").askedWhereItActs(),
	userKeyRoute("POST", "/pages/{pageId}/suggestions", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/suggestions/{commentId}/resolve", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/templates/{blockId}/execute", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/verification", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/view-links", userKeyScopeRead, userKeyPlacePageParam, "pageId"),
	// Requests: asking for a page, a guest or a member, and deciding them.
	userKeyRoute("POST", "/pages/{pageId}/access-requests", userKeyScopeContent, userKeyPlaceAskedAddress, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/guest-requests", userKeyScopeStructure, userKeyPlacePageParam, "pageId").opensToMore(),
	// A guest invite link, made and turned off as a page is shared: by a key
	// that shares pages (structure), in the link's workspace, for pages in it;
	// making one asks before it runs, as a token asks before sharing
	// (page_guest_links.go).
	userKeyRoute("POST", pageGuestLinkCreatePath, userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs().reaching("pageIds"),
	userKeyRoute("POST", pageGuestLinkRevokePath, userKeyScopeStructure, userKeyPlaceGuestLinkParam, "linkId"),
	userKeyRoute("POST", "/access-requests/{requestId}/approve", userKeyScopeAdmin, userKeyPlacePerson, "").askedWhereItActs(),
	userKeyRoute("POST", "/access-requests/{requestId}/decline", userKeyScopeStructure, userKeyPlacePerson, ""),
	userKeyRoute("POST", "/pages/{pageId}/visit", userKeyScopeRead, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/wiki-mutations", userKeyScopeStructure, userKeyPlacePageParam, "pageId"),
	// A page turned into a teamspace makes the teamspace in the page's workspace (teamspace_page_conversion.go).
	userKeyRoute("POST", "/pages/{pageId}/teamspace-conversion", userKeyScopeStructure, userKeyPlacePageParam, "pageId").opensToMore(),
	userKeyRoute("POST", "/pages/{pageId}/wiki-page", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reaching("parentId"),
	userKeyRoute("POST", "/pages/{sourcePageId}/blocks/{blockId}/move", userKeyScopeContent, userKeyPlacePageParam, "sourcePageId").reaching("destinationPageId").askedWhereItOpens(),
	// A part of a move too large for one request, kept till the move names it (block_move_parts.go).
	userKeyRoute("POST", "/pages/{sourcePageId}/blocks/{blockId}/move/parts", userKeyScopeContent, userKeyPlacePageParam, "sourcePageId"),
	// Saving a file an app opened, a block's or a files property's, or keeping it as a copy when someone saved first
	// (page_file_save.go, page_row_file_save.go).
	userKeyRoute("PUT", "/pages/{pageId}/blocks/{blockId}/file", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/blocks/{blockId}/file-copy", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/properties/{propertyId}/files/{fileId}/file", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/properties/{propertyId}/files/{fileId}/file-copy", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	// A file of another workspace copied into a page's, for blocks pasted from there (page_file_bring.go).
	userKeyRoute("POST", "/pages/{pageId}/file-copies", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	// Image-provider requests use the operator's key, never the caller's.
	userKeyRoute("GET", "/cover-images/unsplash", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("POST", "/cover-images/unsplash/{photoId}/selection", userKeyScopeContent, userKeyPlacePerson, "").neverApps(),
	// Reading a link, a picture on another site copied (outside_image_route.go), and where those shown are (outside_image_ask.go).
	userKeyRoute("POST", "/url-metadata", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("GET", "/outside-image", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("POST", "/outside-image/addresses", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	userKeyRoute("DELETE", "/view-links/{viewLinkId}", userKeyScopeRead, userKeyPlacePerson, ""),
	// Workspaces: their content, and their administration.
	userKeyRoute("DELETE", "/workspaces/{workspaceId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/allowed-email-domains/{domain}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/allowed-email-domains/{domain}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/server-sign-in/arrivals/{domain}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/change-probe", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/connection-policies", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/custom-emojis", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/custom-emojis/{emojiId}", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/custom-emojis/{emojiId}", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/data-sources/{dataSourceId}/imports/csv", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reachingPath("dataSourceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/exports", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/exports/{jobId}/cancel", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/exports/{jobId}/retry", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/file-cleanup", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/file-usage-report", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/guests/remove", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	// Who an import named, and what matching them would open, are reads sent as
	// posts: they change nothing, answer only who may change the workspace's
	// pages, and show addresses as the members list, itself a read, shows them
	// (imported_people_mapping_scan.go, people_rule_wait_choices.go). Matching
	// them, and choosing what waits, changes who opens pages.
	userKeyRoute("POST", "/workspaces/{workspaceId}/imported-people/openings", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imported-people/scan", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imported-people/apply", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imported-people/waits", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/left-people/pages", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reaching("parentPageId", "teamspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/archive", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/bundle-sources", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").neverApps().reaching("stagingWorkspaceId"),
	userKeyRoute("PUT DELETE", "/workspaces/{workspaceId}/imports/bundle-sources/{connectionId}", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").neverApps().reaching("stagingWorkspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/archive/uploads", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/archive/uploads/{uploadId}/cancel", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/archive/uploads/{uploadId}/complete", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/imports/archive/uploads/{uploadId}/parts/{partNumber}", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/batches", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reaching("parentPageId", "teamspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/batches/{jobId}/documents", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/batches/{jobId}/items", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/batches/{jobId}/start", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/imports/{jobId}/cancel", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/invitations/{invitationId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/library-pages", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId").reaching("pageIds"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/members", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/membership-requests", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").opensToMore(),
	userKeyRoute("GET", "/workspaces/{workspaceId}/membership-requests", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/member-requests", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/members/{userId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/members/{userId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/members/{userId}/owner", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/members/{userId}/restriction", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notification-read-settlements/{settlementId}/continue", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notifications/archive", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notifications/read", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notifications/state", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notifications/sync", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-import/connections", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/notion-import/connections/{connectionId}", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-import/jobs", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-import/jobs/{jobId}/file-outcomes/{sourceId}/retry", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-import/jobs/{jobId}/retry", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-import/jobs/{jobId}/cancel", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/onboarding/notion-import", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-migrations", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").neverApps(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-migrations/{migrationId}/scan", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").neverApps(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-migrations/{migrationId}/scan/stop", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").neverApps(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/notion-migrations/{migrationId}/plan", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").neverApps(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/notion-migrations/{migrationId}/run", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").neverApps(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/owner-transfer", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/page-visits/remove", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId").reaching("pageIds"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/pages/{pageId}/imports/markdown", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reachingPath("pageId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/pages/{pageId}/imports/markdown/replace", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reachingPath("pageId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/people/lookup", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	// An address the workspace already invited, as a person value names it.
	userKeyRoute("POST", "/workspaces/{workspaceId}/people/invitees", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/people/settings", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/email-digests", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/people/{userId}/profile", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	// People's views, its owner's own properties, and a person's values of them.
	userKeyRoute("PUT", "/workspaces/{workspaceId}/people/views", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/people/properties", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/people/{userId}/values", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/search/events", userKeyScopeRead, userKeyPlaceWorkspaceParam, "workspaceId"),
	// Rebuilding search queues work for every page: a key's first call is a confirmation (2026-11-16).
	userKeyRoute("POST", "/workspaces/{workspaceId}/search/rebuild", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/sidebar-layout", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/sidebar-presets", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/teamspaces/{teamspaceId}/invite-link", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").opensToMore(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/teamspace-mutations", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").opensToMore().askedWhereItOpens().reaching("teamspaceId", "defaultTeamspaceId", "replacementDefaultTeamspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/trash/empty", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/webhooks", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	// A webhook deleted hears nothing more and comes back only with a new secret, as the screen confirms it.
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/webhooks/{webhookId}", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/webhooks/{webhookId}", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/webhooks/{webhookId}/deliveries/{deliveryId}/retry", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/webhooks/{webhookId}/test", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId"),
	// What a person does on a page, row or workspace screen that no rule named,
	// so a key for that workspace alone was told it needed one for all of them
	// (2026-11-07: an agent's own key couldn't react, apply a template, bring a
	// page back from the trash or tick off its task).
	userKeyRoute("PUT", "/pages/{pageId}/reactions", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/reactions/resolve", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/blocks/{blockId}/add-to-page", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/blocks/{blockId}/file-open", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("DELETE", "/pages/{pageId}/blocks/{blockId}/file-open", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("PUT", "/pages/{pageId}/properties/{propertyId}/files/{fileId}/file-open", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("DELETE", "/pages/{pageId}/properties/{propertyId}/files/{fileId}/file-open", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/pages/{pageId}/data-sources/{dataSourceId}/restore", userKeyScopeStructure, userKeyPlacePageParam, "pageId").reachingPath("dataSourceId"),
	userKeyRoute("POST", "/pages/{pageId}/places/search", userKeyScopeRead, userKeyPlacePageParam, "pageId").neverApps(),
	userKeyRoute("POST", "/pages/{pageId}/places/reverse", userKeyScopeRead, userKeyPlacePageParam, "pageId").neverApps(),
	userKeyRoute("POST", "/pages/{id}/text-stored", userKeyScopeRead, userKeyPlacePageParam, "id"),
	// A draft a person's screen made, kept or left there; a key makes none (page_drafts.go).
	userKeyRoute("POST", "/pages/{id}/draft/keep", userKeyScopeContent, userKeyPlacePageParam, "id").neverApps(),
	userKeyRoute("POST", "/pages/{id}/draft/leave", userKeyScopeContent, userKeyPlacePageParam, "id").neverApps(),
	userKeyRoute("POST", "/database-rows/{rowId}/apply-template", userKeyScopeContent, userKeyPlaceRowParam, "rowId").reaching("templateId"),
	userKeyRoute("PUT", "/database-rows/{rowId}/reactions", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("POST", "/database-rows/{rowId}/reactions/resolve", userKeyScopeContent, userKeyPlaceRowParam, "rowId"),
	userKeyRoute("PUT", "/database-containers/{containerId}/favorite", userKeyScopeContent, userKeyPlaceContainerParam, "containerId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/deleted-pages/{pageId}/recover", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/deleted-pages/{pageId}/purge", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").askedWhereItActs(),
	// A workspace's content as its owner manages it in its usage: a page to the trash; one gone for good, a file
	// deleted, a private page whose person left taken over, asked once its handler found it (user_key_acting_ask.go).
	userKeyRoute("POST", "/workspaces/{workspaceId}/content/pages/{pageId}/trash", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/content/pages/{pageId}/delete-permanently", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/content/pages/{pageId}/take-over", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/content/files/{fileId}/delete", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/documents", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("POST", "/workspaces/{workspaceId}/my-tasks", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reaching("dataSourceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/my-tasks/sources", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reaching("dataSourceIds"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/my-tasks/views", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId"),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/my-tasks/{rowId}/done", userKeyScopeContent, userKeyPlaceWorkspaceParam, "workspaceId").reachingPath("rowId"),
	userKeyRoute("POST", "/page-left", userKeyScopeRead, userKeyPlaceBodyPage, "pageId").reaching("rowId"),
	userKeyRoute("POST", "/page-past-viewers", userKeyScopeRead, userKeyPlaceBodyPage, "pageId").reaching("rowId"),
	userKeyRoute("POST", "/collaboration-state/{room}/lacks", userKeyScopeRead, userKeyPlacePageParam, "room").persons(),
	userKeyRoute("POST", "/collaboration-state/{room}/missing", userKeyScopeRead, userKeyPlacePageParam, "room").persons(),
	// Where the pages a device keeps for offline use stand: each must be in
	// the key's workspaces.
	userKeyRoute("POST", "/offline-page-marks", userKeyScopeRead, userKeyPlacePerson, "").neverApps().reaching("pageIds"),
	// What of the copies a device keeps is closed now: each asked about must
	// be in the key's workspaces.
	userKeyRoute("POST", "/closed-copies", userKeyScopeRead, userKeyPlacePerson, "").neverApps().reaching("pageIds", "fileIds"),
	userKeyRoute("POST", "/url-metadata/pdf", userKeyScopeRead, userKeyPlacePerson, "").neverApps(),
	// A deadline's notices: each must be in the key's workspaces (user_key_targets.go).
	userKeyRoute("POST", "/deadline-notices/states", userKeyScopeRead, userKeyPlacePerson, "").reaching("ids"),
	userKeyRoute("POST", "/deadline-notices/{noticeId}/acknowledge", userKeyScopeContent, userKeyPlacePerson, "").reachingPath("noticeId"),
	// A workspace's own administration, held to that workspace as its other
	// settings are; an app's token never does it.
	userKeyRoute("POST", "/workspaces/{workspaceId}/groups", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/groups/{groupId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/groups/{groupId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	// What lets someone in — an invitation's link or token — is read by the
	// scope that makes it, and never by an app: read alone, it was in the hands
	// of whoever held a key that may only read, who could let anyone in by it.
	userKeyRoute("GET PUT", "/workspaces/{workspaceId}/invite-link", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("GET", "/workspaces/{workspaceId}/invitations", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("GET", "/workspaces/{workspaceId}/teamspaces/{teamspaceId}/invite-link", userKeyScopeStructure, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/invite-link/rotate", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("GET POST", "/workspaces/{workspaceId}/name-invitations", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/name-invitations/{invitationId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("PUT", "/workspaces/{workspaceId}/read-log/readers", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/internal-connections/{connectionId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/internal-connections/{connectionId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/owners", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/internal-connections/{connectionId}/owners/{userId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	// A token made again stops the one before, as the screen confirms it.
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/token", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/token/reveal", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/internal-connections/{connectionId}/signing-keys/{keyId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("PATCH", "/workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}/resend", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/internal-connections/{connectionId}/webhooks/{webhookId}/verify", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	// Moving the workspace between servers, by its owner: the code another
	// server sends one here with, and sending this one away, after which it
	// only reads here.
	userKeyRoute("POST DELETE", "/workspaces/{workspaceId}/move-in", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/move-out/check", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/move-out", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	userKeyRoute("DELETE", "/workspaces/{workspaceId}/move-out", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons(),
	userKeyRoute("POST", "/workspaces/{workspaceId}/move-out/where", userKeyScopeAdmin, userKeyPlaceWorkspaceParam, "workspaceId").persons().askedWhereItActs(),
	// Passing an item to someone, as its menu's Send does: a person property
	// filled, the word left as a comment, a share where they can't open it,
	// and the task in a database of the item's workspace.
	userKeyRoute("POST", "/database-rows/{rowId}/send", userKeyScopeContent, userKeyPlaceRowParam, "rowId").reaching("confirmTaskIn"),
	// A file put in a page's block; a public page copied into a workspace.
	userKeyRoute("PUT", "/pages/{pageId}/blocks/{blockId}/file-attach", userKeyScopeContent, userKeyPlacePageParam, "pageId").reaching("fileId"),
	userKeyRoute("DELETE", "/pages/{pageId}/blocks/{blockId}/file-attach", userKeyScopeContent, userKeyPlacePageParam, "pageId"),
	userKeyRoute("POST", "/public/sites/{slug}/duplicate", userKeyScopeContent, userKeyPlaceBodyWorkspace, "workspaceId"),
}
