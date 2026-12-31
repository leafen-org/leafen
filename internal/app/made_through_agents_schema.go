package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an agent's connection left behind, so that ending it ends that too
// (mcp_connection_children.go): the personal access tokens and app passwords
// a connection made name it, as connections, codes and logins did already;
// the agents and logins it allowed do too, those from before with it. What
// is known of an agent but doesn't end with it is kept apart
// (madeThroughAgentsTable): what a person made on the screen of a login it
// allowed, and what one disconnected by then had allowed.

const madeThroughAgentsTable = "leafen_made_through_agents"

// The agent whose login it was made in, or one that allowed it and was
// disconnected before what it allowed ended with it.
const (
	madeThroughLogin   = "login"
	madeThroughAllowed = "allowed"
)

func ensureNativeMadeThroughAgentsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_made_through_agents}} (
			[[made_id]] TEXT PRIMARY KEY NOT NULL,
			[[owner_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[connection_id]] TEXT NOT NULL,
			[[agent_name]] TEXT NOT NULL,
			[[through]] TEXT NOT NULL CHECK ([[through]] IN ('login','allowed')),
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] >= 0)
		)`,
		`CREATE INDEX [[idx_leafen_made_through_agents_connection]] ON {{leafen_made_through_agents}} ([[connection_id]])`,
		`CREATE INDEX [[idx_leafen_made_through_agents_owner]] ON {{leafen_made_through_agents}} ([[owner_id]])`,
		`ALTER TABLE {{leafen_notion_personal_access_tokens}} ADD COLUMN [[created_by_connection]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_app_passwords}} ADD COLUMN [[created_by_connection]] TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE {{leafen_service_app_passwords}} ADD COLUMN [[created_by_connection]] TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX [[idx_leafen_notion_personal_access_tokens_made_by]] ON {{leafen_notion_personal_access_tokens}} ([[created_by_connection]])
			WHERE [[created_by_connection]] <> ''`,
		`CREATE INDEX [[idx_leafen_app_passwords_made_by]] ON {{leafen_app_passwords}} ([[created_by_connection]]) WHERE [[created_by_connection]] <> ''`,
		`CREATE INDEX [[idx_leafen_service_app_passwords_made_by]] ON {{leafen_service_app_passwords}} ([[created_by_connection]])
			WHERE [[created_by_connection]] <> ''`,
		// Which end of a connection's key the audit log has a line of (recordConnectionsExpired): the ones past have none.
		`ALTER TABLE {{leafen_mcp_connections}} ADD COLUMN [[expiry_noted]] INTEGER NOT NULL DEFAULT 0`,
		`UPDATE {{leafen_mcp_connections}} SET [[expiry_noted]] = ` + connectionEndsSQL + `
			WHERE ` + connectionEndsSQL + ` BETWEEN 1 AND CAST(strftime('%s', 'now') AS INTEGER) * 1000`,
		// What an agent still connected allowed ends with it from now on.
		`UPDATE {{leafen_mcp_connections}} SET [[created_by_connection]] = ` + allowedByLiveAgentSQL("leafen_mcp_device_connections", "connection_id", "leafen_mcp_connections", "AND [[asked]].[[widens_connection]] = ''") + `
			WHERE [[created_by_connection]] = '' AND [[revoked_at]] = 0`,
		`UPDATE {{leafen_auth_sessions}} SET [[created_by_connection]] = ` + allowedByLiveAgentSQL("leafen_agent_sign_in_requests", "session_id", "leafen_auth_sessions", "") + `
			WHERE [[created_by_connection]] = '' AND [[revoked_at]] = 0`,
		// What one disconnected since had allowed goes on: nobody is logged out, nor an agent in use cut off, by an
		// update. It is told apart where it is listed, as long as the agent's name is known.
		`INSERT OR IGNORE INTO {{leafen_made_through_agents}} ([[made_id]], [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]])
			SELECT [[made]].[[id]], [[made]].[[owner_id]], [[agent]].[[id]], [[agent]].[[client_name]], 'allowed', MAX([[asked]].[[decided_at]], 0)
			FROM {{leafen_mcp_device_connections}} [[asked]]
			JOIN {{leafen_mcp_connections}} [[made]] ON [[made]].[[id]] = [[asked]].[[connection_id]] AND [[made]].[[revoked_at]] = 0 AND [[made]].[[created_by_connection]] = ''
			JOIN {{leafen_mcp_connections}} [[agent]] ON [[agent]].[[id]] = [[asked]].[[decided_by_connection]]
			WHERE [[asked]].[[decided_by_connection]] <> '' AND [[asked]].[[widens_connection]] = ''`,
		`INSERT OR IGNORE INTO {{leafen_made_through_agents}} ([[made_id]], [[owner_id]], [[connection_id]], [[agent_name]], [[through]], [[created_at]])
			SELECT [[made]].[[id]], [[made]].[[owner_id]], [[asked]].[[decided_by_connection]], [[asked]].[[client_name]], 'allowed', MAX([[asked]].[[decided_at]], 0)
			FROM {{leafen_agent_sign_in_requests}} [[asked]]
			JOIN {{leafen_auth_sessions}} [[made]] ON [[made]].[[id]] = [[asked]].[[session_id]] AND [[made]].[[revoked_at]] = 0 AND [[made]].[[created_by_connection]] = ''
			WHERE [[asked]].[[decided_by_connection]] <> '' AND [[asked]].[[client_name]] <> ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return validateNativeMadeThroughAgentsSchema(app)
}

// connectionsHoldingSQL are the connections that work: each still connected,
// and so is all that let it in (connectionLineageHolds). One made by a key
// whose own row was cleared away long after it ran out doesn't, though it was
// never disconnected: what it had allowed goes on, as after one that was.
const connectionsHoldingSQL = `WITH RECURSIVE [[holding]] ([[id]]) AS (
	SELECT [[id]] FROM {{leafen_mcp_connections}} WHERE [[revoked_at]] = 0 AND [[created_by_connection]] = ''
	UNION
	SELECT [[child]].[[id]] FROM {{leafen_mcp_connections}} [[child]]
		JOIN [[holding]] ON [[holding]].[[id]] = [[child]].[[created_by_connection]] WHERE [[child]].[[revoked_at]] = 0
) SELECT [[id]] FROM [[holding]]`

// allowedByLiveAgentSQL is the connection, still working and its own
// person's, that allowed a row of made: by the request (asked) the row came
// of (madeID); ” for none. A request that only widened a connection there
// was already (which, says which are left out) let nothing in.
func allowedByLiveAgentSQL(asked, madeID, made, which string) string {
	return `COALESCE((SELECT [[asked]].[[decided_by_connection]] FROM {{` + asked + `}} [[asked]]
		JOIN {{leafen_mcp_connections}} [[agent]] ON [[agent]].[[id]] = [[asked]].[[decided_by_connection]]
			AND [[agent]].[[owner_id]] = [[asked]].[[owner_id]] AND [[agent]].[[id]] IN (` + connectionsHoldingSQL + `)
		WHERE [[asked]].[[` + madeID + `]] = {{` + made + `}}.[[id]] AND [[asked]].[[decided_by_connection]] <> {{` + made + `}}.[[id]] ` + which + ` LIMIT 1), '')`
}

func validateNativeMadeThroughAgentsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT
		(SELECT COUNT(*) FROM pragma_table_info('leafen_made_through_agents')) +
		(SELECT COUNT(*) FROM pragma_table_info('leafen_mcp_connections') WHERE [[name]] = 'expiry_noted') +
		(SELECT COUNT(*) FROM pragma_table_info('leafen_notion_personal_access_tokens') WHERE [[name]] = 'created_by_connection') +
		(SELECT COUNT(*) FROM pragma_table_info('leafen_app_passwords') WHERE [[name]] = 'created_by_connection') +
		(SELECT COUNT(*) FROM pragma_table_info('leafen_service_app_passwords') WHERE [[name]] = 'created_by_connection')`).Row(&columns); err != nil {
		return err
	}
	if columns != 10 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}
