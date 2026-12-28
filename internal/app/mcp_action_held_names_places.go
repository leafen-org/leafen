package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/meant"
)

// The rest of what a question names (mcp_action_held_names.go): requests for
// access, teamspaces, blocks and an organization's people, and what a
// server's administrator runs — a device logged in, data set aside, a move
// held, an app's links, webhooks and secrets.

// accessRequestSeen is a request for access as the person asked is shown it.
func (namer *mcpActionNamer) accessRequestSeen(id string) (storedAccessRequest, accessRequestResponse, bool) {
	// dropped read: names in the approval's words only; unread, the request goes unnamed
	request, err := loadAccessRequest(namer.app, id)
	if err != nil {
		return request, accessRequestResponse{}, false
	}
	role, _ := workspaceRoleOf(namer.app, namer.personID, request.WorkspaceID) // dropped read: fails closed
	if visible, err := accessRequestVisible(namer.app, namer.personID, role, request); err != nil || !visible {
		return request, accessRequestResponse{}, false
	}
	response, err := accessRequestResponseFor(namer.app, request, namer.personID)
	return request, response, err == nil
}

// mcpAccessRequestPlaceHeld is what a request asks for: a page or a database,
// or the workspace it would join.
func mcpAccessRequestPlaceHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	request, response, shown := namer.accessRequestSeen(id)
	switch {
	case !shown || response.PageClosed:
		return "", false
	case request.PageID == "":
		return namer.named("workspaceId", request.WorkspaceID, values)
	case strings.TrimSpace(response.PageTitle) != "":
		return meant.OneLine(closedMentionsInTitle(response.PageTitle, namer.language), mcpHeldNameMost), true
	case request.ContainerID != "":
		// The database alone is asked for, not the page it is on.
		return mcpWordsUntitled.in(namer.language), true
	}
	return namer.named("pageId", request.PageID, values)
}

// mcpAccessRequestForHeld is who the request would let in.
func mcpAccessRequestForHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	_, response, shown := namer.accessRequestSeen(id)
	name := meant.OneLine(cmp.Or(response.PrincipalLabel, response.RequesterName), mcpHeldNameMost)
	return name, shown && name != ""
}

// mcpAccessRequestGives is the access an approval gives where the request
// approved says it and the approval doesn't: the one asked for.
func mcpAccessRequestGives(namer *mcpActionNamer, body []byte, values [][2]string) []mcpActionChange {
	requestID, given := mcpPathValue(values, "requestId"), accessRequestDecisionInput{}
	// dropped read: a body that doesn't read is refused before the person is asked
	if _ = json.Unmarshal(body, &given); requestID == "" || strings.TrimSpace(given.Role) != "" {
		return nil
	}
	request, response, shown := namer.accessRequestSeen(requestID)
	line, said := mcpActionValueLines["role"][response.Role]
	if !shown || !said || request.PageID == "" {
		return nil
	}
	return []mcpActionChange{{Key: "role", Named: true, Sent: response.Role, Field: mcpActionFieldLines["role"], After: meant.Said(line)}}
}

// mcpTeamspaceHeld is a teamspace the person sees in its workspace.
func mcpTeamspaceHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	workspaceID, _ := namer.column(`SELECT [[workspace_id]] FROM {{leafen_teamspaces}} WHERE [[id]] = {:id}`, id)
	_, teamspace, _, err := authorizeTeamspace(namer.app, namer.personID, workspaceID, id, false)
	if err != nil { // dropped read: names in the approval's words only; unread, the teamspace goes unnamed
		return "", false
	}
	name := meant.OneLine(teamspace.Name, mcpHeldNameMost)
	return name, name != ""
}

// mcpTeamspaceJoinRequestHeld is who asks to join a teamspace, for who
// answers them (readTeamspaceManagementState).
func mcpTeamspaceJoinRequestHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	row := struct {
		WorkspaceID string `db:"workspace_id"`
		TeamspaceID string `db:"teamspace_id"`
		Name        string `db:"name"`
	}{}
	// dropped read: names in the approval's words only; unread, the request goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[request]].[[workspace_id]], [[request]].[[teamspace_id]], ` + accountNameSQL("person") + ` AS [[name]]
		FROM {{leafen_teamspace_join_requests}} [[request]] JOIN {{users}} [[person]] ON [[person]].[[id]] = [[request]].[[user_id]]
		WHERE [[request]].[[id]] = {:id}`).Bind(dbx.Params{"id": id}).One(&row); err != nil {
		return "", false
	}
	_, _, decision, manages, err := authorizeTeamspacePeople(namer.app, namer.personID, row.WorkspaceID, row.TeamspaceID)
	if err != nil || !manages || decision.MembersLocked { // dropped read: fails closed, as the namer's reads do
		return "", false
	}
	name := meant.OneLine(row.Name, mcpHeldNameMost)
	return name, name != ""
}

// mcpWorkspaceGuestHeld is a guest a request takes out of the workspace, for
// who may take them out: an account by its name, as the guests' list has it.
// One sent as an address reads as sent.
func mcpWorkspaceGuestHeld(namer *mcpActionNamer, key string, values [][2]string) (string, bool) {
	workspaceID := mcpPathValue(values, "workspaceId")
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeWorkspaceGuestRemoval(namer.app, namer.personID, workspaceID, []string{key}); err != nil {
		return "", false
	}
	name := ""
	// dropped read: names in the approval's words only; unread, the guest goes unnamed
	if err := namer.app.DB().NewQuery(workspaceGuestSharesSQL + `
		SELECT ` + accountNameSQL("person") + ` FROM {{users}} [[person]]
		WHERE [[person]].[[id]] = {:key} AND EXISTS (SELECT 1 FROM [[guest_share]] WHERE [[guest_key]] = {:key})`).
		Bind(dbx.Params{"workspaceId": workspaceID, "key": key}).Row(&name); err != nil {
		return "", false
	}
	name = meant.OneLine(name, mcpHeldNameMost)
	return name, name != ""
}

// mcpPageBlockHeld is a block of a page the person reads: a database by its
// name, any other by what it says.
func mcpPageBlockHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	if name, found := namer.named("blockId", id, values); found {
		return name, true
	}
	block, found, err := loadStoredNotionBlock(namer.app, id)
	if err != nil || !found || block.PageID != mcpPathValue(values, "sourcePageId") || !namer.opens(block.PageID) { // dropped read: names in the approval's words only; unread, the block goes unnamed
		return "", false
	}
	words := meant.OneLine(pageMentionBlockWords(namer.app, block, pageMentionBlockSayer(namer.app, namer.personID, block.WorkspaceID)), mcpHeldNameMost)
	return words, words != ""
}

// mcpOrganizationTargetHeld is the member or the group a change to an
// organization is of, for who manages its people.
func mcpOrganizationTargetHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	organizationID := mcpPathValue(values, "organizationId")
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeOrganization(namer.app, namer.personID, organizationID, permissionOrganizationPeopleAdmin); err != nil {
		return "", false
	}
	name := ""
	// dropped read: names in the approval's words only; unread, the target goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[name]] FROM {{` + organizationGroupsTable + `}} WHERE [[id]] = {:id} AND [[organization_id]] = {:organization}
		UNION ALL SELECT ` + accountNameSQL("person") + ` FROM {{leafen_organization_memberships}} [[member]]
			JOIN {{users}} [[person]] ON [[person]].[[id]] = [[member]].[[user]]
			WHERE [[member]].[[id]] = {:id} AND [[member]].[[organization]] = {:organization} LIMIT 1`).
		Bind(dbx.Params{"id": id, "organization": organizationID}).Row(&name); err != nil {
		return "", false
	}
	name = meant.OneLine(name, mcpHeldNameMost)
	return name, name != ""
}

// mcpAccountDeviceHeld is a device an account is logged in on, as the
// server's administrator sees it: what it is, and when it logged in. A key
// names it by the handle it was given (userKeySessionHandle).
func mcpAccountDeviceHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	if !namer.admin {
		return "", false
	}
	accountID := mcpPathValue(values, "accountId")
	row := struct {
		UserAgent string `db:"user_agent"`
		AppWindow bool   `db:"app_window"`
		CreatedAt int64  `db:"created_at"`
	}{}
	// dropped read: names in the approval's words only; unread, the device goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[user_agent]], [[app_window]], [[created_at]] FROM {{` + authSessionsTable + `}}
		WHERE [[id]] = {:id} AND [[owner_id]] = {:account}`).
		Bind(dbx.Params{"id": userKeySessionOfHandle(namer.app, userKeyAuthority{ConnectionID: namer.connectionID}, accountID, id), "account": accountID}).One(&row); err != nil {
		return "", false
	}
	device := signInDeviceIn(row.UserAgent, row.AppWindow, namer.language)
	return namer.at(mcpWordsLoggedInAt, row.CreatedAt, cmp.Or(device, mcpWordsAnyDevice.in(namer.language))), true
}

// mcpHeldUndoHeld is the page of a move that can't go back, as the server's
// data page lists it to its administrator.
func mcpHeldUndoHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	if !namer.admin {
		return "", false
	}
	kind, err := heldUndoKind(namer.app, id)
	if err != nil { // dropped read: names in the approval's words only; unread, the move goes unnamed
		return "", false
	}
	pageID, err := undoHoldPageOf(namer.app, id, kind)
	if err != nil { // dropped read: names in the approval's words only; unread, the move goes unnamed
		return "", false
	}
	return namer.named("pageId", pageID, values)
}

// mcpAsideFolderHeld is data a restore or a takeover set aside, by when.
func mcpAsideFolderHeld(namer *mcpActionNamer, folder string, _ [][2]string) (string, bool) {
	if !namer.admin {
		return "", false
	}
	// dropped read: names in the approval's words only; unread, the data goes unnamed
	asides, _ := readRestoreAsides(restoreWorkDir(namer.app.DataDir()))
	at := slices.IndexFunc(asides, func(aside restoreAside) bool { return aside.Folder == folder })
	if at < 0 {
		return "", false
	}
	return namer.at(mcpWordsSetAsideAt, asides[at].At), true
}

// mcpBackupProtectionWays are what opens a protected backup, as its settings call them.
var mcpBackupProtectionWays = map[string]mcpWords{
	scheduledBackupWrapCode: {"복구 코드", "Recovery code"}, scheduledBackupWrapPassword: {"비밀번호", "Password"},
}

func mcpBackupProtectionWayHeld(namer *mcpActionNamer, way string, _ [][2]string) (string, bool) {
	words, found := mcpBackupProtectionWays[way]
	return words.in(namer.language), found
}

// appManifestRun is what an installed app says of itself, to its administrator.
func (namer *mcpActionNamer) appManifestRun(values [][2]string) (storedAppInstall, appManifest, bool) {
	if !namer.admin {
		return storedAppInstall{}, appManifest{}, false
	}
	install, err := loadAppInstall(namer.app, mcpPathValue(values, "installId"))
	if err != nil { // dropped read: names in the approval's words only; unread, what is the app's goes unnamed
		return install, appManifest{}, false
	}
	_, manifest, err := loadAppPackage(namer.app, install.PackageHash)
	return install, manifest, err == nil // dropped read: names in the approval's words only; unread, what is the app's goes unnamed
}

// inLanguage is an app's own name for something, else its English one, else its key.
func (namer *mcpActionNamer) inLanguage(names map[string]string, key string) string {
	return meant.OneLine(cmp.Or(names[namer.language], names[accountLanguageEn], key), mcpHeldNameMost)
}

// mcpAppGuestLinkHeld is an invite link to an app, by the room it opens and
// when it was made: a link has no name.
func mcpAppGuestLinkHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	install, manifest, shown := namer.appManifestRun(values)
	if !shown {
		return "", false
	}
	row := struct {
		Room    string `db:"room"`
		Created int64  `db:"created"`
	}{}
	// dropped read: names in the approval's words only; unread, the link goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[room]], [[created]] FROM {{leafen_app_guest_links}} WHERE [[id]] = {:id} AND [[install_id]] = {:install}`).
		Bind(dbx.Params{"id": id, "install": install.ID}).One(&row); err != nil {
		return "", false
	}
	names := map[string]string{}
	if manifest.Guests != nil {
		names = manifest.Guests.Names[row.Room]
	}
	return namer.at(mcpWordsMadeAt, row.Created, namer.inLanguage(names, row.Room)), true
}

// mcpAppHookHeld is a webhook an app takes calls by, as its app calls it.
func mcpAppHookHeld(namer *mcpActionNamer, key string, values [][2]string) (string, bool) {
	_, manifest, _ := namer.appManifestRun(values)
	at := slices.IndexFunc(manifest.Webhooks, func(webhook appManifestWebhook) bool { return webhook.Key == key })
	if at < 0 {
		return "", false
	}
	return namer.inLanguage(manifest.Webhooks[at].Name, key), true
}

// mcpAppSecretHeld is a secret an app asks for, by the name it asks by.
func mcpAppSecretHeld(namer *mcpActionNamer, name string, values [][2]string) (string, bool) {
	_, manifest, _ := namer.appManifestRun(values)
	return name, appDeclaredSecrets(manifest)[name] != nil
}
