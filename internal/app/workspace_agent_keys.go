package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's owner sees every agent key that reaches the workspace —
// whose it is, what it may do, when it was made and last used, and when it
// ends or that it renews itself — and ends any of them ("모든 개인 액세스
// 토큰"). A key's value is
// never shown here. The list is the settings' "연결" route's
// (?kind=agent-keys), and ending one its disconnect's (?kind=agent-key).
// Another person's key is ended by the owner signed in, never by a key.

const (
	workspaceAgentKeysKind = "agent-keys"
	workspaceAgentKeyKind  = "agent-key"
	workspaceAgentKeysMost = 500
)

type workspaceAgentKeyResponse struct {
	ID     string                    `json:"id"`
	Name   string                    `json:"name"`
	Person workspaceConnectionPerson `json:"person"`
	// An agent connection, its person's in all their workspaces, rather than
	// an MCP token (connection_person_rights.go).
	Agent bool `json:"agent"`
	// An OAuth connection renews itself while its agent uses it, and has no end said.
	OAuth      bool  `json:"oauth"`
	CreatedAt  int64 `json:"createdAt"`
	LastUsedAt int64 `json:"lastUsedAt,omitzero"`
	ExpiresAt  int64 `json:"expiresAt,omitzero"`
	// "active", or "expired" for a key past its end.
	Status string `json:"status"`
	// Where the workspace's organization's key policy refuses it now:
	// "keysOff" or "keyDays" (key_list_policy.go).
	KeyRefusal string `json:"keyRefusal,omitempty"`
	// The agent that let it in, and what ends with it (mcp_connection_let_in.go).
	ConnectedBy *mcpConnectedBy     `json:"connectedBy,omitempty"`
	LetIn       *mcpConnectionLetIn `json:"letIn,omitempty"`
}

type workspaceAgentKeysResponse struct {
	Items []workspaceAgentKeyResponse `json:"items"`
}

func listWorkspaceAgentKeys(event *core.RequestEvent, authorization workspaceAuthorization) error {
	if authorization.Role != workspaceRoleOwner {
		return workspaceConnectionError(event, errWorkspaceConnectionNotFound, "agent-keys")
	}
	rows := []struct {
		ID         string `db:"id"`
		Name       string `db:"client_name"`
		OwnerID    string `db:"owner_id"`
		OwnerName  string `db:"owner_name"`
		Agent      bool   `db:"agent_connection"`
		OAuth      bool   `db:"oauth"`
		Created    int64  `db:"created"`
		LastUsedAt int64  `db:"last_used_at"`
		ExpiresAt  int64  `db:"token_expires_at"`
		MadeAt     int64  `db:"token_made_at"`
		ClientID   string `db:"oauth_client_id"`
		RefreshEnd int64  `db:"refresh_expires_at"`
	}{}
	now := time.Now().UnixMilli()
	if err := event.App.DB().NewQuery(`
		SELECT [[connection]].[[id]], [[connection]].[[client_name]], [[connection]].[[owner_id]],
			COALESCE([[person]].[[name]], '') AS [[owner_name]], [[connection]].[[agent_connection]],
			[[connection]].[[oauth_client_id]] <> '' AS [[oauth]], [[connection]].[[created]],
			[[connection]].[[last_used_at]], [[connection]].[[token_expires_at]], [[connection]].[[token_made_at]],
			[[connection]].[[oauth_client_id]], [[connection]].[[refresh_expires_at]]
		FROM {{leafen_mcp_connections}} [[connection]]
		JOIN {{leafen_mcp_connection_workspaces}} [[scope]] ON [[scope]].[[connection_id]] = [[connection]].[[id]]
		LEFT JOIN {{users}} [[person]] ON [[person]].[[id]] = [[connection]].[[owner_id]]
		WHERE [[scope]].[[workspace_id]] = {:workspaceId} AND [[connection]].[[revoked_at]] = 0
			AND [[connection]].[[app_install_id]] = ''
		ORDER BY [[connection]].[[created]] DESC, [[connection]].[[id]] DESC
		LIMIT {:limit}
	`).Bind(dbx.Params{"workspaceId": authorization.WorkspaceID, "limit": workspaceAgentKeysMost}).All(&rows); err != nil {
		return workspaceConnectionError(event, err, "agent-keys")
	}
	response := workspaceAgentKeysResponse{Items: make([]workspaceAgentKeyResponse, 0, len(rows))}
	for _, row := range rows {
		item := workspaceAgentKeyResponse{
			ID: row.ID, Name: row.Name, Person: workspaceConnectionPerson{ID: row.OwnerID, Name: row.OwnerName},
			Agent: row.Agent, OAuth: row.OAuth, CreatedAt: row.Created, LastUsedAt: row.LastUsedAt, Status: "active",
		}
		// One past its end stays listed: what it let in goes on until it is
		// disconnected (mcp_connection_children.go).
		if !row.OAuth {
			item.ExpiresAt = row.ExpiresAt
		}
		if end := map[bool]int64{false: row.ExpiresAt, true: row.RefreshEnd}[row.OAuth]; end > 0 && end <= now {
			item.Status = "expired"
		}
		if item.Status == "active" {
			// As the person's own list judges it (mcp_connection_list_key_policy.go).
			connection := storedMCPConnection{Created: row.Created, TokenMadeAt: row.MadeAt, TokenExpiresAt: row.ExpiresAt, OAuthClientID: row.ClientID}
			refused, _, err := keyPolicyRefusalsOf(event.App, connection, row.RefreshEnd, []string{authorization.WorkspaceID})
			if err != nil {
				return workspaceConnectionError(event, err, "agent-keys")
			}
			item.KeyRefusal = keyListRefusalWord(refused[authorization.WorkspaceID])
		}
		response.Items = append(response.Items, item)
	}
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	letIn, err := connectionsLetIn(event.App, ids, currentBrowserSessionID(event), authorization.WorkspaceID)
	if err != nil {
		return workspaceConnectionError(event, err, "agent-keys")
	}
	by, err := connectedByAgents(event.App, mcpConnectionsTable, ids, authorization.WorkspaceID)
	if err != nil {
		return workspaceConnectionError(event, err, "agent-keys")
	}
	for index := range response.Items {
		response.Items[index].LetIn, response.Items[index].ConnectedBy = letIn[response.Items[index].ID], by[response.Items[index].ID]
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// disconnectWorkspaceAgentKey ends a key that reaches the workspace: its
// person's own, or any, by the workspace's owner.
func disconnectWorkspaceAgentKey(event *core.RequestEvent, userID string) error {
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	keyID := strings.TrimSpace(event.Request.PathValue("grantId"))
	disconnect := func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, userID, workspaceID, permissionWorkspaceRead)
		if err != nil {
			return err
		}
		var ownerID string
		var endedAt int64
		if err := txApp.DB().NewQuery(`SELECT [[connection]].[[owner_id]], [[connection]].[[revoked_at]] FROM {{leafen_mcp_connections}} [[connection]]
			JOIN {{leafen_mcp_connection_workspaces}} [[scope]] ON [[scope]].[[connection_id]] = [[connection]].[[id]]
			WHERE [[connection]].[[id]] = {:id} AND [[scope]].[[workspace_id]] = {:workspaceId}
				AND [[connection]].[[app_install_id]] = ''`).
			Bind(dbx.Params{"id": keyID, "workspaceId": workspaceID}).Row(&ownerID, &endedAt); err != nil {
			return err
		}
		_, keyed := userKeyOf(event)
		if ownerID != userID && (authorization.Role != workspaceRoleOwner || keyed) {
			return errWorkspaceConnectionNotFound
		}
		// One that ended meanwhile, with the agent that let it in say, is as asked.
		if endedAt != 0 {
			return nil
		}
		now := time.Now().UnixMilli()
		if _, found, err := revokeMCPConnectionsInTransaction(txApp,
			mcpConnectionRevocationFilter{OwnerID: ownerID, ClientKey: keyID, WorkspaceID: workspaceID, By: userID,
				KeepsSession: currentBrowserSessionID(event)}, now); err != nil {
			return err
		} else if !found {
			return errWorkspaceConnectionNotFound
		}
		return nil
	}
	// Its agent is cut off at once, as the screen's confirmation says: a
	// key's call asks its person once the key would end (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, disconnect)
	if err == nil {
		_, err = sayConnectionEnds(event, keyID, workspaceID)
	}
	if err == nil {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(disconnect)
	}
	if err != nil {
		return workspaceConnectionError(event, err, "disconnect")
	}
	return event.NoContent(http.StatusNoContent)
}
