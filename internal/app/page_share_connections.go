package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page is shared with a connection of its workspace — an internal
// integration, or one a person let in — by putting the page in the pages the
// connection reaches, as the page's "연결" menu does
// (page_notion_connections.go), not by a share kept with the page's others:
// what a connection reaches is read from its pages alone
// (notion_page_authorization.go), so such a share, kept for any ID sent, was
// answered as made and opened the page to nothing.

// shareableConnection is a connection a page may be shared with.
type shareableConnection struct {
	GrantID  string `db:"id"`
	ClientID string `db:"client_id"`
	Scope    string `db:"scope"`
}

// loadShareableConnection finds an active connection of the workspace by an
// ID its lists give it: its grant's, or an internal integration's own. One of
// another workspace, or one that ended, is found no more than an ID of
// nothing, so an answer tells none of them apart.
func loadShareableConnection(app core.App, workspaceID, id string) (shareableConnection, bool, error) {
	connection := shareableConnection{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[id]], [[client_id]], [[scope]] FROM {{leafen_notion_oauth_grants}}
		WHERE [[workspace_id]]={:workspaceId} AND [[status]]='active' AND ([[id]]={:id} OR [[client_id]]={:clientId})
		LIMIT 1
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "id": id, "clientId": internalConnectionClientPrefix + id,
	}), &connection)
	return connection, found && id != "", err
}

// sharePageWithConnection puts the page in the pages the connection a share
// names reaches, and gives how it reaches the page now. What it does there is
// what its capabilities let it, whatever the share says, so a role narrower
// than those is refused rather than given as wider.
func sharePageWithConnection(app core.App, authorization pageAuthorization, input publicMutationInput) (*publicMutationNotionConnection, error) {
	workspaceID := authorization.Workspace.WorkspaceID
	named, found, err := loadShareableConnection(app, workspaceID, input.PrincipalID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, publicMutationFieldRefused(publicMutationFieldPrincipalID,
			"principalId names no active connection of the page's workspace: it is a connection's id as GET /workspaces/{workspaceId}/internal-connections "+
				"lists it, or its grantId as GET /pages/{pageId}/app-connections does; an app that list names is shared with as a person is, "+
				"principalType user and its userId")
	}
	needs := connectionShareRole(pageNotionCapabilitiesOf(named.ClientID, named.Scope))
	if shareRoleRank(input.Role) < shareRoleRank(needs) {
		return nil, publicMutationFieldRefused(publicMutationFieldRole,
			"role is %s or wider: this connection's capabilities let it do that on every page it reaches, whatever a share says; "+
				"an internal integration's are changed at PATCH /workspaces/{workspaceId}/internal-connections/{connectionId}", needs)
	}
	if err := changePageNotionConnection(app, authorization, named.GrantID, true); err != nil {
		return nil, err
	}
	// A share kept for it, which gave it nothing, goes.
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_permissions}} WHERE [[page_id]]={:pageId} AND [[principal_type]]={:type}
			AND [[principal_id]] IN ({:grantId}, {:connectionId})
	`).Bind(dbx.Params{
		"pageId": authorization.Page.Id, "type": publicMutationPrincipalIntegration, "grantId": named.GrantID,
		"connectionId": strings.TrimPrefix(named.ClientID, internalConnectionClientPrefix),
	}).Execute(); err != nil {
		return nil, err
	}
	connections, err := loadPageNotionConnections(app, authorization.Workspace.PrincipalID, workspaceID, authorization.Page)
	if err != nil {
		return nil, err
	}
	for _, connection := range connections {
		if connection.GrantID == named.GrantID {
			return &connection, nil
		}
	}
	return nil, errPublicMutationFailed
}

// connectionShareRole is the role a connection's capabilities come to on a
// page it reaches.
func connectionShareRole(capabilities []string) string {
	role := publicMutationRoleView
	for _, capability := range capabilities {
		switch capability {
		case "insert_content", "update_content":
			return publicMutationRoleEdit
		case "insert_comments":
			role = publicMutationRoleComment
		}
	}
	return role
}

// refuseConnectionShareRole refuses a role for a share kept for a connection
// before a page was shared with one as its menu does: it gives nothing at any
// role, and is only taken off.
func refuseConnectionShareRole(changed *storedPublicMutationPermission) error {
	if changed == nil || changed.PrincipalType != publicMutationPrincipalIntegration {
		return nil
	}
	return publicMutationFieldRefused(publicMutationFieldPermissionID,
		"permissionId names a share kept for a connection, which gives it nothing: take it off with remove_permission, "+
			"and share the page with the connection itself with grant_permission, principalType integration")
}
