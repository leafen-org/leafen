package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What works as a person without their being there — the agents they
// connected, their MCP tokens and personal access tokens — ends with their
// account, and stood nowhere its administrator could see before ending it:
// their devices alone were listed, so an agent working for someone who was
// leaving went unseen (2026-12-31). It stands under the devices by its name
// and kind, when it was made and when it last worked, read alone. What it is,
// or was, used for stays its person's: no key, no address, no page or
// workspace it reaches is here.

// administratorAccountConnectionsShown is how many are listed, the ones used
// last first: more than a person may keep of agents and of one workspace's
// tokens together.
const administratorAccountConnectionsShown = 200

// administratorAccountConnectionsOf are what works as the account now. An
// agent whose key ran out is among them until it is disconnected, as what it
// let in goes on; one connected through sign-in is not once that ended
// (countActiveMCPConnections).
func administratorAccountConnectionsOf(app core.App, accountID string, now time.Time) ([]administratorAccountConnection, error) {
	rows := []struct {
		Personal      bool   `db:"personal"`
		Name          string `db:"name"`
		Agent         bool   `db:"agent"`
		OAuthClientID string `db:"oauth_client_id"`
		CreatedAt     int64  `db:"created_at"`
		LastUsedAt    int64  `db:"last_used_at"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT 0 AS [[personal]], [[client_name]] AS [[name]], [[agent_connection]] AS [[agent]], [[oauth_client_id]],
			[[created]] AS [[created_at]], [[last_used_at]]
		FROM {{leafen_mcp_connections}} INDEXED BY [[idx_leafen_mcp_connections_owner_created]]
		WHERE [[owner_id]] = {:account} AND [[app_install_id]] = '' AND [[request_id]] NOT LIKE 'agent-session:%'
			AND [[revoked_at]] = 0 AND ([[oauth_client_id]] = '' OR [[refresh_expires_at]] > {:now})
		UNION ALL
		SELECT 1, [[name]], 0, '', [[created_at]], COALESCE([[last_used_at]], 0)
		FROM {{leafen_notion_personal_access_tokens}}
		WHERE [[creator_id]] = {:account} AND [[status]] = 'active' AND [[expires_at]] > {:now}
		ORDER BY [[last_used_at]] DESC, [[created_at]] DESC, [[name]]
		LIMIT {:limit}
	`).Bind(dbx.Params{"account": accountID, "now": now.UnixMilli(), "limit": administratorAccountConnectionsShown}).All(&rows); err != nil {
		return nil, err
	}
	connections := make([]administratorAccountConnection, 0, len(rows))
	for _, row := range rows {
		connection := administratorAccountConnection{
			Kind: connectionKindListed(storedConnectionKind(row.Agent, row.OAuthClientID)), Name: row.Name,
			CreatedAt: time.UnixMilli(row.CreatedAt).UTC().Format(time.RFC3339Nano),
		}
		if row.Personal {
			connection.Kind = administratorAccountConnectionPersonalToken
		}
		if row.LastUsedAt > 0 {
			connection.LastUsedAt = time.UnixMilli(row.LastUsedAt).UTC().Format(time.RFC3339Nano)
		}
		connections = append(connections, connection)
	}
	return connections, nil
}
