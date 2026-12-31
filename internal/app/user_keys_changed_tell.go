package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// tellKeysChanged has everything people's keys hold open — a page's socket, a
// workspace's, an MCP stream, a service's live line or canvas — read its key
// again at once, as one of theirs ended or may do less than it did: left to
// its next look, a canvas an agent had open took what it wrote for half a
// minute after its connection was removed. Which of a person's keys changed is
// each one's own to read, and the others go on. Once the change is saved.
func tellKeysChanged(app core.App, ownerIDs ...string) {
	recheckCollaborationAccessAfterCommit(app)
	notifyMCPCredentialRegistryAfterCommit(app)
	endSignInWaits(app, ownerIDs...)
}

// tellOrganizationKeysChanged is tellKeysChanged for everyone with a key that
// reaches one of an organization's workspaces, as its key policy changed. One
// that couldn't list them leaves each to its next look.
func tellOrganizationKeysChanged(app core.App, organizationID string) {
	owners := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[connection]].[[owner_id]] FROM {{leafen_mcp_connections}} [[connection]]
		JOIN {{leafen_mcp_connection_workspaces}} [[scope]] ON [[scope]].[[connection_id]] = [[connection]].[[id]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[scope]].[[workspace_id]]
		WHERE [[connection]].[[revoked_at]] = 0 AND [[workspace]].[[organization]] = {:organization}`).
		Bind(dbx.Params{"organization": organizationID}).Column(&owners); err != nil {
		app.Logger().Warn("the keys of an organization couldn't be read as its policy changed", "error", err)
		return
	}
	tellKeysChanged(app, owners...)
}

// ownersOfEnded are the people whose connections ended.
func ownersOfEnded(ended []endedConnection) []string {
	owners := make([]string, 0, len(ended))
	for _, connection := range ended {
		owners = append(owners, connection.OwnerID)
	}
	return owners
}
