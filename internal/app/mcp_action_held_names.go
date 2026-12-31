package app

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/meant"
)

// What a question about a key, a connection, a webhook or a request is
// about, by name: which token an agent would revoke, which service it would
// disconnect. Its person was asked whether to "delete a webhook" with the
// webhook's ID alone beside it, and could allow another than they meant.
//
// Each is named only to who is shown it on its own screen, as its route
// lets them act on it: a name it can't read, or of what the person isn't
// shown, is left out. Two of one name are told apart by when each was made.
// Where the route says one thing by a name others use too ({id}, {tokenId}),
// mcpActionPathCalled says what it is there.
//
// A route whose person is asked and whose path names something neither here
// nor in mcpActionPathNamed stops a development build
// (mcp_action_names_check.go).

// mcpHeldNamer names one thing by the ID a route's path has for it; values
// are the path's own.
type mcpHeldNamer func(namer *mcpActionNamer, id string, values [][2]string) (string, bool)

var mcpHeldNames map[string]mcpHeldNamer

func init() {
	mcpHeldNames = map[string]mcpHeldNamer{
		"agentConnectionId":      mcpAgentConnectionHeld,
		"mcpServiceId":           mcpServiceHeld,
		"mcpServiceTool":         mcpServiceToolHeld,
		"workspaceConnectionId":  mcpWorkspaceConnectionHeld,
		"internalConnectionId":   mcpInternalConnectionHeld,
		"signingKeyId":           mcpSigningKeyHeld,
		"webhookId":              mcpWebhookHeld,
		"personalAccessTokenId":  mcpPersonalAccessTokenHeld,
		"organizationTokenId":    mcpOrganizationTokenHeld,
		"scimTokenId":            mcpSCIMTokenHeld,
		"appRegistrationId":      mcpAppRegistrationHeld,
		"workspaceAppId":         mcpWorkspaceAppHeld,
		"appPasswordId":          mcpAppPasswordHeld,
		"approvedClientId":       mcpApprovedClientHeld,
		"platformAppId":          mcpPlatformAppHeld,
		"accessRequestId":        mcpAccessRequestPlaceHeld,
		"accessRequestFor":       mcpAccessRequestForHeld,
		"teamspaceId":            mcpTeamspaceHeld,
		"teamspaceJoinRequestId": mcpTeamspaceJoinRequestHeld,
		"pageBlockId":            mcpPageBlockHeld,
		"pageShareId":            mcpPageShareHeld,
		"sharedDatabaseId":       mcpSharedDatabaseHeld,
		"workspaceGuestId":       mcpWorkspaceGuestHeld,
		"pageRuleId":             mcpPageRuleHeld,
		"pageConnectionId":       mcpPageConnectionHeld,
		"organizationTargetId":   mcpOrganizationTargetHeld,
		"accountDeviceId":        mcpAccountDeviceHeld,
		"heldUndoId":             mcpHeldUndoHeld,
		"asideFolder":            mcpAsideFolderHeld,
		"backupProtectionWay":    mcpBackupProtectionWayHeld,
		"appGuestLinkId":         mcpAppGuestLinkHeld,
		"appHookKey":             mcpAppHookHeld,
		"appSecretName":          mcpAppSecretHeld,
		"takeLinkId":             mcpTakeLinkHeld,
		"bringInId":              mcpBringInHeld,
	}
}

// mcpActionPathCalled are the path values that say something else by a name
// they share, by where in the route each is.
var mcpActionPathCalled = []struct{ under, name, called string }{
	{"/pages/{id}", "id", "pageId"},
	{"/pages/{sourcePageId}/blocks/", "sourcePageId", "pageId"},
	{"/pages/{sourcePageId}/blocks/", "blockId", "pageBlockId"},
	{"/admin/sso/", "connectionId", "ssoConnectionId"},
	{"/admin/sso/", "groupId", "companyGroupId"},
	{"/scim/tokens/", "tokenId", "scimTokenId"},
	{"/mcp/connections/", "id", "agentConnectionId"},
	{"/mcp-services/", "serviceId", "mcpServiceId"},
	{"/mcp-services/tools/", "tool", "mcpServiceTool"},
	{"/workspaces/{workspaceId}/connections/", "grantId", "workspaceConnectionId"},
	{"/internal-connections/", "connectionId", "internalConnectionId"},
	{"/signing-keys/", "keyId", "signingKeyId"},
	{"/personal-access-tokens/", "tokenId", "personalAccessTokenId"},
	{"/notion-admin-tokens/", "tokenId", "organizationTokenId"},
	{"/account/app-passwords/", "passwordId", "appPasswordId"},
	{"/workspaces/{workspaceId}/apps/", "appId", "workspaceAppId"},
	{" /apps/{appId}", "appId", "appRegistrationId"},
	{"/mcp-governance/", "clientId", "approvedClientId"},
	{"/platform-apps/", "appId", "platformAppId"},
	{"/access-requests/", "requestId", "accessRequestId"},
	{"/sessions/", "sessionId", "accountDeviceId"},
	{"/admin/held-undos/", "jobId", "heldUndoId"},
	{"/restore/kept/", "folder", "asideFolder"},
	{"/backups/protection/", "way", "backupProtectionWay"},
	{"/guests/links/", "linkId", "appGuestLinkId"},
	{"/take-links/", "linkId", "takeLinkId"},
	{"/hooks/", "hook", "appHookKey"},
	{"/admin/apps/installs/{installId}/secrets/", "name", "appSecretName"},
}

// mcpActionPathUnsaid are the path values a question doesn't name, each with
// what says what it is about instead.
var mcpActionPathUnsaid = map[string]string{
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/commit {jobId}": "the account, which has one cleanup at a time, is named, and who takes over what it owns (mcpAccountHandsOn)",
	"POST /admin/accounts/{accountId}/cleanup/{jobId}/cancel {jobId}": "the account, which has one cleanup at a time, is named",
}

// mcpActionPathSays says a question names a route's path value, or needs not.
func mcpActionPathSays(operation, name string) bool {
	called := mcpActionPathName(operation, name)
	return mcpActionPathNamed[called] || mcpHeldNames[called] != nil || mcpActionPathUnsaid[operation+" {"+name+"}"] != ""
}

// mcpHeldNameMost is the longest name a question says: the rest is cut.
const mcpHeldNameMost = 80

var (
	mcpWordsMadeAt     = mcpWords{"%s, %s에 만듦", "%s, made %s"}
	mcpWordsLoggedInAt = mcpWords{"%s, %s에 로그인", "%s, logged in %s"}
	mcpWordsSetAsideAt = mcpWords{"%s에 따로 둠", "Set aside %s"}
	mcpWordsAnyDevice  = mcpWords{"알 수 없는 기기", "Unknown device"}
)

// mcpHeldKept is where a thing kept in a table has its name: the column of
// it, that of when it was made (ms), who among the asked is shown it
// ([[held]], by {:person} and what else the condition binds) and which
// others it could be taken for ([[twin]] beside [[held]]).
type mcpHeldKept struct{ table, name, made, shown, among string }

// kept reads a thing's name, told apart from another of the same name by
// when it was made.
func (namer *mcpActionNamer) kept(id string, from mcpHeldKept, more dbx.Params) (string, bool) {
	row := struct {
		Name string `db:"name"`
		Made int64  `db:"made"`
		Twin bool   `db:"twin"`
	}{}
	params := dbx.Params{"id": id, "person": namer.personID}
	for key, value := range more {
		params[key] = value
	}
	// dropped read: names in the approval's words only; unread, the thing goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[held]].[[` + from.name + `]] AS [[name]], [[held]].[[` + from.made + `]] AS [[made]],
			EXISTS (SELECT 1 FROM {{` + from.table + `}} [[twin]] WHERE [[twin]].[[id]] <> [[held]].[[id]]
				AND [[twin]].[[` + from.name + `]] = [[held]].[[` + from.name + `]] AND ` + from.among + `) AS [[twin]]
		FROM {{` + from.table + `}} [[held]] WHERE [[held]].[[id]] = {:id} AND ` + from.shown).Bind(params).One(&row); err != nil {
		return "", false
	}
	return namer.toldApart(row.Name, row.Made, row.Twin)
}

// toldApart is a name on one line, with when it was made where another has it too.
func (namer *mcpActionNamer) toldApart(name string, made int64, twin bool) (string, bool) {
	name = meant.OneLine(name, mcpHeldNameMost)
	if name == "" || !twin {
		return name, name != ""
	}
	return namer.at(mcpWordsMadeAt, made, name), true
}

// at says a time on the person's clock after what the words take first.
func (namer *mcpActionNamer) at(words mcpWords, millis int64, before ...any) string {
	return fmt.Sprintf(words.in(namer.language), append(before, personClockText(time.UnixMilli(millis), personLocation(namer.app, namer.personID)))...)
}

// mcpPathValue is another of the route's path values, by its name as the route writes it.
func mcpPathValue(values [][2]string, name string) string {
	for _, value := range values {
		if value[0] == name {
			return value[1]
		}
	}
	return ""
}

// inWorkspace is the workspace the path names, and whether the person is its
// owner; found is false for one they aren't in.
func (namer *mcpActionNamer) inWorkspace(values [][2]string) (params dbx.Params, owner, found bool) {
	workspaceID := mcpPathValue(values, "workspaceId")
	role, _ := workspaceRoleOf(namer.app, namer.personID, workspaceID) // dropped read: fails closed, as the namer's reads do
	return dbx.Params{"workspace": workspaceID, "owner": role == workspaceRoleOwner}, role == workspaceRoleOwner, role != ""
}

// mcpAgentConnectionHeld is one of the person's own agents or MCP tokens.
func mcpAgentConnectionHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	return namer.kept(id, mcpHeldKept{table: "leafen_mcp_connections", name: "client_name", made: "created",
		shown: `[[held]].[[owner_id]] = {:person}`,
		among: `[[twin]].[[owner_id]] = [[held]].[[owner_id]] AND [[twin]].[[revoked_at]] = 0`}, nil)
}

// mcpServiceHeld is an outside service the person connected, by the name
// they gave it, its own, or its address's.
func mcpServiceHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	stored, err := loadMCPService(namer.app, namer.personID, id)
	if err != nil { // dropped read: names in the approval's words only; unread, the service goes unnamed
		return "", false
	}
	name := meant.OneLine(cmp.Or(strings.TrimSpace(stored.Name), mcpAddressHost(stored.URL)), mcpHeldNameMost)
	return name, name != ""
}

// mcpServiceToolHeld is a tool of one of those, by its title or name.
func mcpServiceToolHeld(namer *mcpActionNamer, name string, values [][2]string) (string, bool) {
	serviceID := mcpPathValue(values, "serviceId")
	if _, shown := namer.named("mcpServiceId", serviceID, values); !shown {
		return "", false
	}
	tool, found, err := mcpServiceToolNamed(namer.app, serviceID, name)
	if err != nil || !found { // dropped read: names in the approval's words only; unread, the tool goes unnamed
		return "", false
	}
	return meant.OneLine(cmp.Or(strings.TrimSpace(tool.Title), tool.Name), mcpHeldNameMost), true
}

// mcpWorkspaceConnectionHeld is a program connected to a workspace, for its
// owner or who connected it, or one of the person's own agents in it.
func mcpWorkspaceConnectionHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	params, _, inside := namer.inWorkspace(values)
	if !inside {
		return "", false
	}
	const shown = `.[[workspace_id]] = {:workspace} AND ({:owner} OR `
	if name, found := namer.kept(id, mcpHeldKept{table: "leafen_notion_oauth_grants", name: "client_name", made: "created_at",
		shown: `[[held]]` + shown + `[[held]].[[owner_id]] = {:person})`,
		among: `[[twin]]` + shown + `[[twin]].[[owner_id]] = {:person}) AND [[twin]].[[status]] = 'active'`}, params); found {
		return name, true
	}
	return namer.named("agentConnectionId", id, values)
}

// mcpInternalConnectionHeld is a workspace's internal connection, for the
// workspace's owner or the connection's.
func mcpInternalConnectionHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	params, _, inside := namer.inWorkspace(values)
	if !inside {
		return "", false
	}
	shown := func(row string) string {
		return row + `.[[workspace_id]] = {:workspace} AND ({:owner} OR EXISTS (SELECT 1 FROM {{leafen_notion_internal_connection_owners}} [[theirs]]
			WHERE [[theirs]].[[connection_id]] = ` + row + `.[[id]] AND [[theirs]].[[user_id]] = {:person}))`
	}
	return namer.kept(id, mcpHeldKept{table: "leafen_notion_internal_connections", name: "name", made: "created_at",
		shown: shown(`[[held]]`), among: shown(`[[twin]]`)}, params)
}

// mcpSigningKeyHeld is a key of an internal connection, by the ID its owner gave it.
func mcpSigningKeyHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	connectionID := mcpPathValue(values, "connectionId")
	if _, shown := namer.named("internalConnectionId", connectionID, values); !shown {
		return "", false
	}
	return namer.kept(id, mcpHeldKept{table: internalConnectionSigningKeysTable, name: "key_id", made: "created_at",
		shown: `[[held]].[[connection_id]] = {:connection}`,
		among: `[[twin]].[[connection_id]] = {:connection} AND [[twin]].[[revoked_at]] = 0`}, dbx.Params{"connection": connectionID})
}

// mcpWebhookHeld is a webhook, by what it is described as or where it sends:
// the server alone, as an address's path may be its secret. One of an
// internal connection's is shown as the connection is; a workspace's, to its
// owner and who made it.
func mcpWebhookHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	params, _, inside := namer.inWorkspace(values)
	if !inside {
		return "", false
	}
	described, where := "[[description]]", `[[workspace_id]] = {:workspace} AND [[kind]] = 'leafen' AND ({:owner} OR [[owner_id]] = {:person})`
	if connectionID := mcpPathValue(values, "connectionId"); connectionID != "" {
		if _, shown := namer.named("internalConnectionId", connectionID, values); !shown {
			return "", false
		}
		params["connection"] = connectionID
		// Its description is the connection's own name, said before it.
		described = "''"
		where = `[[workspace_id]] = {:workspace} AND [[connection_id]] = (SELECT 'notion:' || [[grant_id]]
			FROM {{leafen_notion_internal_connections}} WHERE [[id]] = {:connection})`
	}
	params["person"] = namer.personID
	rows := []struct {
		ID          string `db:"id"`
		URL         string `db:"url"`
		Description string `db:"description"`
		Created     int64  `db:"created"`
	}{}
	// dropped read: names in the approval's words only; unread, the webhook goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[id]], [[url]], ` + described + ` AS [[description]], [[created]] FROM {{leafen_webhook_subscriptions}}
		WHERE ` + where).Bind(params).All(&rows); err != nil {
		return "", false
	}
	named, times, made := "", map[string]int{}, int64(0)
	for _, row := range rows {
		name := meant.OneLine(cmp.Or(strings.TrimSpace(row.Description), mcpAddressHost(row.URL)), mcpHeldNameMost)
		times[name]++
		if row.ID == id {
			named, made = name, row.Created
		}
	}
	return namer.toldApart(named, made, times[named] > 1)
}

func mcpAddressHost(address string) string {
	parsed, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return ""
	}
	return parsed.Host
}

// mcpPersonalAccessTokenHeld is a workspace's personal access token, for its
// owner or who made it.
func mcpPersonalAccessTokenHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	params, _, inside := namer.inWorkspace(values)
	if !inside {
		return "", false
	}
	const shown = `.[[workspace_id]] = {:workspace} AND ({:owner} OR `
	return namer.kept(id, mcpHeldKept{table: "leafen_notion_personal_access_tokens", name: "name", made: "created_at",
		shown: `[[held]]` + shown + `[[held]].[[creator_id]] = {:person})`,
		among: `[[twin]]` + shown + `[[twin]].[[creator_id]] = {:person}) AND [[twin]].[[status]] = 'active'`}, params)
}

// mcpOrganizationTokenHeld is an organization's token, for its owner.
func mcpOrganizationTokenHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	organizationID := mcpPathValue(values, "organizationId")
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeOrganization(namer.app, namer.personID, organizationID, permissionOrganizationOwner); err != nil {
		return "", false
	}
	return namer.kept(id, mcpHeldKept{table: "leafen_notion_admin_tokens", name: "label", made: "created",
		shown: `[[held]].[[organization_id]] = {:organization}`,
		among: `[[twin]].[[organization_id]] = {:organization} AND [[twin]].[[status]] = 'active'`}, dbx.Params{"organization": organizationID})
}

// mcpSCIMTokenHeld is a token an SSO connection's directory writes with, for
// who runs the connection.
func mcpSCIMTokenHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	connectionID := mcpPathValue(values, "connectionId")
	if !namer.admin && !namer.runsConnection(connectionID) {
		return "", false
	}
	return namer.kept(id, mcpHeldKept{table: "leafen_scim_tokens", name: "label", made: "created_at",
		shown: `[[held]].[[connection_id]] = {:connection}`,
		among: `[[twin]].[[connection_id]] = {:connection} AND [[twin]].[[status]] = 'active'`}, dbx.Params{"connection": connectionID})
}

// mcpAppRegistrationHeld is a program the person registered.
func mcpAppRegistrationHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	return namer.kept(id, mcpHeldKept{table: "leafen_app_registrations", name: "client_name", made: "created",
		shown: `[[held]].[[owner_id]] = {:person}`, among: `[[twin]].[[owner_id]] = {:person}`}, nil)
}

// mcpWorkspaceAppHeld is one of those added to a workspace, for its owner.
func mcpWorkspaceAppHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	params, owner, _ := namer.inWorkspace(values)
	if !owner {
		return "", false
	}
	name := ""
	// dropped read: names in the approval's words only; unread, the app goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[person]].[[name]] FROM {{leafen_integration_accounts}} [[account]]
		JOIN {{users}} [[person]] ON [[person]].[[id]] = [[account]].[[user_id]]
		WHERE [[account]].[[app_id]] = {:id} AND [[account]].[[workspace_id]] = {:workspace} AND [[account]].[[removed_at]] = 0`).
		Bind(dbx.Params{"id": id, "workspace": params["workspace"]}).Row(&name); err != nil {
		return "", false
	}
	name = meant.OneLine(name, mcpHeldNameMost)
	return name, name != ""
}

// mcpAppPasswordHeld is a password the person made for another program, to an
// installed app or to a service.
func mcpAppPasswordHeld(namer *mcpActionNamer, id string, _ [][2]string) (string, bool) {
	for _, table := range []string{appPasswordsTable, serviceAppPasswordsTable} {
		if name, found := namer.kept(id, mcpHeldKept{table: table, name: "name", made: "created_at",
			shown: `[[held]].[[user_id]] = {:person}`, among: `[[twin]].[[user_id]] = {:person}`}, nil); found {
			return name, true
		}
	}
	return "", false
}

// mcpApprovedClientHeld is a program an organization lets connect, for who
// runs its connections.
func mcpApprovedClientHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	organizationID := mcpPathValue(values, "organizationId")
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeOrganization(namer.app, namer.personID, organizationID, permissionOrganizationIntegrationsAdmin); err != nil {
		return "", false
	}
	name := ""
	// dropped read: names in the approval's words only; unread, the client goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[name]] FROM {{` + organizationMCPApprovedClientsTable + `}} WHERE [[organization_id]] = {:organization}
		AND [[workspace_id]] = {:workspace} AND [[client_id]] = {:id}`).
		Bind(dbx.Params{"organization": organizationID, "workspace": mcpPathValue(values, "workspaceId"), "id": id}).Row(&name); err != nil {
		return "", false
	}
	name = meant.OneLine(cmp.Or(strings.TrimSpace(name), id), mcpHeldNameMost)
	return name, name != ""
}

// mcpPlatformAppHeld is one of the platform's apps an organization turns on
// or off in its pages, for the same.
func mcpPlatformAppHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeOrganization(namer.app, namer.personID, mcpPathValue(values, "organizationId"), permissionOrganizationIntegrationsAdmin); err != nil {
		return "", false
	}
	name := meant.OneLine(nameOfPagesApp(context.Background(), namer.personID, id), mcpHeldNameMost)
	return name, name != ""
}
