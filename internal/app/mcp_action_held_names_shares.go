package app

import (
	"cmp"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"leafen.org/leafen/internal/meant"
)

// What a page's own sharing is, by the ID a request's body gives for it: the
// share it changes or takes away, the rule, the connection. Each to who may
// change it, as its route asks.

var mcpWordsCreatedBy = mcpWords{"생성자", "Created by"}

// mcpSharedDatabaseHeld is the database of a page whose own sharing a request
// changes, for who may change it.
func mcpSharedDatabaseHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizeInlineDatabase(namer.app, namer.personID, mcpPathValue(values, "pageId"), id, pageAccessRoleFullAccess); err != nil {
		return "", false
	}
	titles, sources, err := databaseContainerNamesAsRead(namer.app, readerCloser(namer.app, namer.personID), []string{id})
	if err != nil { // dropped read: names in the approval's words only; unread, the database goes unnamed
		return "", false
	}
	name := meant.OneLine(mcpNamedOrCalled(closedMentionsInTitle(titles[id], namer.language), func() string {
		return untitledDatabaseSourcesNameIn(namer.language, sources[id])
	}), mcpHeldNameMost)
	return cmp.Or(name, mcpWordsUntitled.in(namer.language)), true
}

// mcpDatabaseShareHeld is who a database's own share is with, as its share
// window names them.
func mcpDatabaseShareHeld(namer *mcpActionNamer, id, pageID, databaseID string) (string, bool) {
	// dropped read: fails closed, as the namer's reads do.
	authorization, err := authorizeInlineDatabase(namer.app, namer.personID, pageID, databaseID, pageAccessRoleFullAccess)
	if err != nil {
		return "", false
	}
	name := ""
	// dropped read: names in the approval's words only; unread, the share goes unnamed
	if err := namer.app.DB().NewQuery(`SELECT [[named]].[[principal_label]] FROM (
			SELECT ` + publicMutationPrincipalColumnsSQL + ` FROM {{leafen_database_shares}} [[permission]]
			` + publicMutationPrincipalJoinsSQL + `
			WHERE [[permission]].[[id]]={:id} AND [[permission]].[[page_id]]={:pageId}
				AND [[permission]].[[container_id]]={:containerId} AND [[permission]].[[workspace_id]]={:workspaceId}) [[named]]`).
		Bind(dbx.Params{"id": id, "pageId": pageID, "containerId": databaseID, "workspaceId": authorization.Workspace.WorkspaceID}).
		Row(&name); err != nil {
		return "", false
	}
	name = meant.OneLine(name, mcpHeldNameMost)
	return name, name != ""
}

// mcpPageShareHeld is who a page's share is with, as the share window names
// them; a database row's page by the row its own route gives, a share of one
// database of the page by that database's own (mcpDatabaseShareHeld).
func mcpPageShareHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	if databaseID := mcpPathValue(values, "sharedDatabaseId"); databaseID != "" {
		return mcpDatabaseShareHeld(namer, id, mcpPathValue(values, "pageId"), databaseID)
	}
	pageID := cmp.Or(mcpPathValue(values, "pageId"), mcpPathValue(values, "rowId"))
	// dropped read: fails closed, as the namer's reads do.
	if _, err := authorizePublicMutationChange(namer.app, namer.personID, pageID,
		publicMutationInput{Action: publicMutationActionRemovePermission, PermissionID: id}); err != nil {
		return "", false
	}
	share, err := loadPublicMutationAuditShare(namer.app, pageID, `[[permission]].[[id]]={:id}`, dbx.Params{"id": id})
	if err != nil || share == nil { // dropped read: names in the approval's words only; unread, the share goes unnamed
		return "", false
	}
	name := meant.OneLine(share.Name, mcpHeldNameMost)
	return name, name != ""
}

// mcpPageRuleHeld is a database's page rule, by the property whose people it
// gives access.
func mcpPageRuleHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	pageID := mcpPathValue(values, "pageId")
	// dropped read: fails closed, as the namer's reads do.
	authorization, err := authorizePublicMutationManager(namer.app, namer.personID, pageID)
	if err != nil {
		return "", false
	}
	rules, err := loadDatabasePageRules(namer.app, authorization.Workspace.WorkspaceID, pageID)
	at := slices.IndexFunc(rules.Rules, func(rule publicMutationPageRule) bool { return rule.ID == id })
	if err != nil || at < 0 { // dropped read: names in the approval's words only; unread, the rule goes unnamed
		return "", false
	}
	if rules.Rules[at].PropertyID == databasePageRuleCreator {
		return mcpWordsCreatedBy.in(namer.language), true
	}
	of := slices.IndexFunc(rules.Properties, func(property publicMutationRuleProperty) bool {
		return property.PropertyID == rules.Rules[at].PropertyID
	})
	if of < 0 {
		return "", false
	}
	name := meant.OneLine(rules.Properties[of].Name, mcpHeldNameMost)
	return name, name != ""
}

// mcpPageConnectionHeld is a connection of the page, or one it can have: an
// app of the workspace's, by its account or by its share of the page, or
// another connection by its grant.
func mcpPageConnectionHeld(namer *mcpActionNamer, id string, values [][2]string) (string, bool) {
	// dropped read: fails closed, as the namer's reads do.
	authorization, manageable, err := authorizePageAppConnections(namer.app, namer.personID, mcpPathValue(values, "pageId"))
	if err != nil || !manageable {
		return "", false
	}
	// dropped read: names in the approval's words only; unread, the connection goes unnamed
	listed, err := pageAppConnectionsResponse(namer.app, authorization, manageable)
	if err != nil {
		return "", false
	}
	// A share names an integration by any of its IDs (sharePageWithConnection).
	// dropped read: names in the approval's words only; unread, the connection goes unnamed
	if named, found, err := loadShareableConnection(namer.app, authorization.Workspace.WorkspaceID, id); err == nil && found {
		id = named.GrantID
	}
	for _, connection := range listed.NotionConnections {
		if connection.GrantID == id {
			name := meant.OneLine(connection.Name, mcpHeldNameMost)
			return name, name != ""
		}
	}
	account := id
	for _, connection := range listed.Connections {
		if connection.ShareID == id {
			account = connection.PrincipalID
		}
	}
	for _, app := range listed.Apps {
		if app.UserID == account {
			name := meant.OneLine(cmp.Or(app.Name, app.AppID), mcpHeldNameMost)
			return name, name != ""
		}
	}
	return "", false
}
