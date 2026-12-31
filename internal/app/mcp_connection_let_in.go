package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a person is told of an agent's connections beside the connections
// themselves: which agent let one in, on the lists of agents and of logins;
// and, as they are about to disconnect one, what ends with it
// (revokeConnectionChildren) and what doesn't, though it was made on the
// screen of a login that agent allowed (letInBy.Login).

// connectionLetInNamesMost is how many agents are named, the rest counted.
const connectionLetInNamesMost = 3

// connectionTreeSQL is each connection asked about ({:ids}) with all it let
// in, however many times over, while it is still connected.
const connectionTreeSQL = `WITH RECURSIVE [[tree]] ([[root]], [[id]]) AS (
	SELECT [[value]], [[value]] FROM json_each({:ids})
	UNION
	SELECT [[tree]].[[root]], [[child]].[[id]] FROM [[tree]]
		JOIN {{leafen_mcp_connections}} [[child]] ON [[child]].[[created_by_connection]] = [[tree]].[[id]] AND [[child]].[[revoked_at]] = 0
) `

// agentNamedToSQL is an agent's name for the one told ({:workspace}).
const agentNamedToSQL = `CASE WHEN {:workspace} = '' OR EXISTS (SELECT 1 FROM {{leafen_mcp_connection_workspaces}} [[scope]]
	WHERE [[scope]].[[connection_id]] = [[agent]].[[id]] AND [[scope]].[[workspace_id]] = {:workspace}) THEN [[agent]].[[client_name]] ELSE '' END`

// connectionsLetIn is what ends with each connection and what stays, for
// those that let anything in; sparing is the browser that asks, whose login
// stays. To a workspace's owner (workspaceID, "" for its person) an agent
// that doesn't reach the workspace is counted and not named.
func connectionsLetIn(app core.App, connectionIDs []string, sparing, workspaceID string) (map[string]*mcpConnectionLetIn, error) {
	found := map[string]*mcpConnectionLetIn{}
	if len(connectionIDs) == 0 {
		return found, nil
	}
	ids, err := json.Marshal(connectionIDs)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"ids": string(ids), "now": time.Now().UnixMilli(), "sparing": sparing, "workspace": workspaceID}
	of := func(root string) *mcpConnectionLetIn {
		if found[root] == nil {
			found[root] = &mcpConnectionLetIn{}
		}
		return found[root]
	}
	type named struct {
		Root  string `db:"root"`
		Name  string `db:"name"`
		Agent bool   `db:"agent"`
	}
	agents, stay := []named{}, []named{}
	if err := app.DB().NewQuery(connectionTreeSQL + `SELECT [[tree]].[[root]], ` + agentNamedToSQL + ` AS [[name]] FROM [[tree]]
		JOIN {{leafen_mcp_connections}} [[agent]] ON [[agent]].[[id]] = [[tree]].[[id]] AND [[agent]].[[app_install_id]] = ''
		WHERE [[tree]].[[id]] <> [[tree]].[[root]] ORDER BY [[agent]].[[created]], [[agent]].[[id]]`).Bind(params).All(&agents); err != nil {
		return nil, err
	}
	for _, agent := range agents {
		one := of(agent.Root)
		if one.AgentCount++; agent.Name != "" && len(one.Agents) < connectionLetInNamesMost {
			one.Agents = append(one.Agents, agent.Name)
		}
	}
	// What was made on the screen of a login one of them allowed, while it works.
	if err := app.DB().NewQuery(connectionTreeSQL + `SELECT [[tree]].[[root]], [[agent]].[[id]] IS NOT NULL AS [[agent]],
			CASE WHEN [[agent]].[[id]] IS NULL THEN '' ELSE ` + agentNamedToSQL + ` END AS [[name]] FROM [[tree]]
		JOIN {{leafen_made_through_agents}} [[made]] ON [[made]].[[connection_id]] = [[tree]].[[id]] AND [[made]].[[through]] = '` + madeThroughLogin + `'
		LEFT JOIN {{leafen_mcp_connections}} [[agent]] ON [[agent]].[[id]] = [[made]].[[made_id]] AND [[agent]].[[revoked_at]] = 0
		WHERE [[agent]].[[id]] IS NOT NULL
			OR EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} WHERE [[id]] = [[made]].[[made_id]] AND [[revoked_at]] = 0 AND [[expires_at]] > {:now})
			OR EXISTS (SELECT 1 FROM {{leafen_notion_personal_access_tokens}} WHERE [[id]] = [[made]].[[made_id]] AND [[status]] = 'active' AND [[expires_at]] > {:now})
			OR EXISTS (SELECT 1 FROM {{leafen_app_passwords}} WHERE [[id]] = [[made]].[[made_id]])
			OR EXISTS (SELECT 1 FROM {{leafen_service_app_passwords}} WHERE [[id]] = [[made]].[[made_id]])
		ORDER BY [[made]].[[created_at]], [[made]].[[made_id]]`).Bind(params).All(&stay); err != nil {
		return nil, err
	}
	for _, made := range stay {
		one := of(made.Root)
		if !made.Agent {
			one.StayingOthers++
		} else if one.StayingAgentCount++; made.Name != "" && len(one.StayingAgents) < connectionLetInNamesMost {
			one.StayingAgents = append(one.StayingAgents, made.Name)
		}
	}
	counted := []struct {
		Root   string `db:"root"`
		Logins int    `db:"logins"`
		Tokens int    `db:"tokens"`
	}{}
	if err := app.DB().NewQuery(connectionTreeSQL + `SELECT [[tree]].[[root]],
			SUM((SELECT COUNT(*) FROM {{leafen_auth_sessions}} WHERE [[created_by_connection]] = [[tree]].[[id]]
				AND [[revoked_at]] = 0 AND [[expires_at]] > {:now} AND [[id]] <> {:sparing})) AS [[logins]],
			SUM((SELECT COUNT(*) FROM {{leafen_notion_personal_access_tokens}} WHERE [[created_by_connection]] = [[tree]].[[id]] AND [[created_by_connection]] <> ''
					AND [[status]] = 'active' AND [[expires_at]] > {:now})
				+ (SELECT COUNT(*) FROM {{leafen_app_passwords}} WHERE [[created_by_connection]] = [[tree]].[[id]] AND [[created_by_connection]] <> '')
				+ (SELECT COUNT(*) FROM {{leafen_service_app_passwords}} WHERE [[created_by_connection]] = [[tree]].[[id]] AND [[created_by_connection]] <> '')) AS [[tokens]]
		FROM [[tree]] GROUP BY [[tree]].[[root]]`).Bind(params).All(&counted); err != nil {
		return nil, err
	}
	for _, each := range counted {
		if each.Logins+each.Tokens > 0 {
			one := of(each.Root)
			one.Logins, one.Tokens = each.Logins, each.Tokens
		}
	}
	return found, nil
}

// tellConnectionsLetIn says beside each of a person's connections, but one
// disconnected, who let it in and what would end with it.
func tellConnectionsLetIn(event *core.RequestEvent, connections []mcpConnectionListItem) error {
	ids := make([]string, 0, len(connections))
	for _, connection := range connections {
		if connection.RevokedAt == nil {
			ids = append(ids, connection.ID)
		}
	}
	letIn, err := connectionsLetIn(event.App, ids, currentBrowserSessionID(event), "")
	if err != nil {
		return err
	}
	by, err := connectedByAgents(event.App, mcpConnectionsTable, ids, "")
	if err != nil {
		return err
	}
	for index := range connections {
		connections[index].LetIn, connections[index].ConnectedBy = letIn[connections[index].ID], by[connections[index].ID]
	}
	return nil
}

// connectedByAgents is the agent that let each of these in — connections or
// logins, rows of table — by the name it is connected under, or was where it
// was disconnected before what it allowed ended with it; none for one its
// person let in, whose agent isn't known any more, or, for a workspace's
// owner, whose agent doesn't reach the workspace.
func connectedByAgents(app core.App, table string, madeIDs []string, workspaceID string) (map[string]*mcpConnectedBy, error) {
	found := map[string]*mcpConnectedBy{}
	if len(madeIDs) == 0 {
		return found, nil
	}
	ids, err := json.Marshal(madeIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID    string `db:"id"`
		Name  string `db:"name"`
		Ended bool   `db:"ended"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[made]].[[id]], ` + agentNamedToSQL + ` AS [[name]], [[agent]].[[revoked_at]] <> 0 AS [[ended]] FROM {{` + table + `}} [[made]]
			JOIN {{leafen_mcp_connections}} [[agent]] ON [[agent]].[[id]] = [[made]].[[created_by_connection]]
			WHERE [[made]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION ALL SELECT [[made_id]], [[agent_name]], 1 FROM {{leafen_made_through_agents}}
			WHERE ({:workspace} = '' OR EXISTS (SELECT 1 FROM {{leafen_mcp_connection_workspaces}} [[scope]]
				WHERE [[scope]].[[connection_id]] = {{leafen_made_through_agents}}.[[connection_id]] AND [[scope]].[[workspace_id]] = {:workspace}))
			AND [[through]] = '` + madeThroughAllowed + `' AND [[made_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": string(ids), "workspace": workspaceID}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.Name != "" && found[row.ID] == nil {
			found[row.ID] = &mcpConnectedBy{Name: row.Name, Disconnected: row.Ended}
		}
	}
	return found, nil
}
