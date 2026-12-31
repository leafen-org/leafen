package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a key or agent connection lets in ends with it. A connection's own
// person's way in — another key or connection, a code or a login at an
// address that becomes one, a login on a browser or a device, a personal
// access token, an app password — that the connection made, or that it
// allowed for its person who asked it to (leafen_connection_requests,
// leafen_sign_in_requests), names it, however it came
// (created_by_connection). It holds only while that connection, and the one
// that let that in, still do; and disconnecting one ends all of it, here:
// what a person cuts off leaves nothing behind that goes on working.
//
// What isn't its person's way in doesn't end so: an account it made for
// someone else and their login, a page or an app it shared, an app
// installed. Nor does what a person made themself on the screen of a login
// it allowed: that is told as the connection is disconnected
// (mcp_connection_let_in.go), for them to end where they don't know it.

// connectionLineageHolds says whether the connection, and each connection
// that let it in however far back (parent_chain.go), is still connected; a
// lineage that comes back on itself holds none.
func connectionLineageHolds(app core.App, connectionID string) (bool, error) {
	for chain := (parentChain[string]{}); connectionID != ""; {
		if !chain.climb(connectionID) {
			return false, nil
		}
		row := struct {
			RevokedAt int64  `db:"revoked_at"`
			CreatedBy string `db:"created_by_connection"`
		}{}
		err := app.DB().NewQuery(`SELECT [[revoked_at]], [[created_by_connection]] FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": connectionID}).One(&row)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return false, nil
			}
			return false, err
		}
		if row.RevokedAt != 0 {
			return false, nil
		}
		connectionID = row.CreatedBy
	}
	return true, nil
}

// noteLetInBy records the connection that let a record in.
func noteLetInBy(app core.App, table, id, connectionID string) error {
	if connectionID == "" || id == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{` + table + `}} SET [[created_by_connection]] = {:maker}
		WHERE [[id]] = {:id} AND [[created_by_connection]] = ''`).
		Bind(dbx.Params{"maker": connectionID, "id": id}).Execute()
	return err
}

// connectionsEnding are connections just disconnected, whose makings end
// now: by whom (By, their person or a workspace's owner), at the browser
// that asked (KeepsSession, "" for none): the one login there stays, though
// one of them allowed it, so that nobody logs themself out by cutting an
// agent off.
type connectionsEnding struct {
	IDs          []string
	At           int64
	By           string
	KeepsSession string
	// Unsaid leaves the connections themselves out of the audit log, whose
	// line of what ended them says it: an account disabled, an app removed.
	Unsaid bool
}

// endConnections ends the live connections where says (over
// leafen_mcp_connections), with what each let in, and says how many ended:
// every way a connection ends comes here. In one transaction with what asks
// for it, where there is one.
func endConnections(app core.App, where string, params dbx.Params, ending connectionsEnding) (int, error) {
	ended := []endedConnection{}
	err := app.RunInTransaction(func(txApp core.App) error {
		bound := maps.Clone(params)
		bound["endedAt"], bound["retireAfter"] = ending.At, ending.At+int64(mcpCredentialRetentionMilliseconds)
		if err := txApp.DB().NewQuery(`UPDATE {{leafen_mcp_connections}} SET [[revoked_at]] = {:endedAt}, [[retire_after]] = {:retireAfter}
			WHERE [[revoked_at]] = 0 AND (` + where + `) RETURNING [[id]], [[owner_id]], [[client_name]], [[app_install_id]]`).Bind(bound).All(&ended); err != nil {
			return err
		}
		if len(ended) == 0 {
			return nil
		}
		ending.IDs = make([]string, 0, len(ended))
		for _, connection := range ended {
			ending.IDs = append(ending.IDs, connection.ID)
		}
		if !ending.Unsaid {
			if err := recordConnectionsEnded(txApp, ended, ending.By, ending.At); err != nil {
				return err
			}
		}
		// Their calls and streams over MCP stop once it is saved, and what
		// their keys hold open.
		tellKeysChanged(txApp, ownersOfEnded(ended)...)
		return revokeConnectionChildren(txApp, ending)
	})
	return len(ended), err
}

// revokeConnectionChildren ends what the connections let in, and what that
// let in in turn, however many times over: each connection is ended once.
func revokeConnectionChildren(app core.App, ending connectionsEnding) error {
	seen := parentChain[string]{}
	for _, id := range ending.IDs {
		seen.climb(id)
	}
	for by := ending.IDs; len(by) > 0; {
		encoded, err := json.Marshal(by)
		if err != nil {
			return err
		}
		params := dbx.Params{"by": string(encoded), "now": ending.At, "retireAfter": ending.At + int64(mcpCredentialRetentionMilliseconds),
			"keeps": ending.KeepsSession}
		const letInByThese = `[[created_by_connection]] IN (SELECT [[value]] FROM json_each({:by}))`
		for _, statement := range []string{
			// The browser that asks is its person's from here on.
			`UPDATE {{leafen_auth_sessions}} SET [[created_by_connection]] = '' WHERE [[id]] = {:keeps} AND ` + letInByThese,
			`UPDATE {{leafen_notion_personal_access_tokens}} SET [[status]] = 'revoked', [[revoked_at]] = {:now}, [[updated_at]] = {:now}
				WHERE [[status]] = 'active' AND ` + letInByThese,
			`DELETE FROM {{leafen_app_passwords}} WHERE ` + letInByThese,
			`DELETE FROM {{leafen_service_app_passwords}} WHERE ` + letInByThese,
			// What was allowed and nobody picked up yet.
			`DELETE FROM {{leafen_mcp_connection_codes}} WHERE [[used_at]] = 0 AND ` + letInByThese,
			`DELETE FROM {{leafen_mcp_oauth_authorizations}} WHERE ` + letInByThese,
			`UPDATE {{leafen_mcp_device_connections}} SET [[status]] = 'declined', [[scope]] = '', [[decided_at]] = {:now}
				WHERE [[status]] = 'approved' AND [[decided_by_connection]] IN (SELECT [[value]] FROM json_each({:by}))`,
			`UPDATE {{leafen_agent_sign_in_requests}} SET [[status]] = 'declined', [[decided_at]] = {:now}
				WHERE [[status]] = 'approved' AND [[decided_by_connection]] IN (SELECT [[value]] FROM json_each({:by}))`,
		} {
			if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return err
			}
		}
		if _, err := endSignIns(app, letInByThese, dbx.Params{"by": string(encoded)}); err != nil {
			return err
		}
		children := []endedConnection{}
		if err := app.DB().NewQuery(`UPDATE {{leafen_mcp_connections}} SET [[revoked_at]] = {:now}, [[retire_after]] = {:retireAfter}
			WHERE [[revoked_at]] = 0 AND ` + letInByThese + `
			RETURNING [[id]], [[owner_id]], [[client_name]], [[app_install_id]], [[created_by_connection]]`).Bind(params).All(&children); err != nil {
			return err
		}
		if err := recordConnectionsEnded(app, children, ending.By, ending.At); err != nil {
			return err
		}
		tellKeysChanged(app, ownersOfEnded(children)...)
		by = make([]string, 0, len(children))
		for _, child := range children {
			if seen.climb(child.ID) {
				by = append(by, child.ID)
			}
		}
	}
	return nil
}

// letGoOfExpiredConnection has what a connection let in stand by itself as
// the connection's own row goes: one never disconnected, whose key ran out
// long ago. Running out ends nothing it let in — a key made again goes on
// —, so neither does being cleared away.
func letGoOfExpiredConnection(ctx context.Context, app core.App, id string, now int64) error {
	due := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id} AND [[revoked_at]] = 0
		AND [[retire_after]] > 0 AND ` + mcpConnectionCleanupDueExpression() + ` <= {:now}`).
		WithContext(ctx).Bind(dbx.Params{"id": id, "now": now}).Row(&due); err != nil || due == 0 {
		return err
	}
	for _, table := range letInTables {
		if _, err := app.DB().NewQuery(`UPDATE {{` + table + `}} SET [[created_by_connection]] = '' WHERE [[created_by_connection]] = {:id}`).
			WithContext(ctx).Bind(dbx.Params{"id": id}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// letInTables hold what a connection lets in, each row naming it.
var letInTables = []string{mcpConnectionsTable, authSessionsTable, notionPersonalAccessTokensTable, appPasswordsTable, serviceAppPasswordsTable,
	mcpConnectionCodesTable, mcpOAuthAuthorizationsTable}
