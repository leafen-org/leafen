package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An account blocked by someone else — its password reset by an
// administrator or the server's command, turned off, suspended or
// deprovisioned by its organization, or put up for deletion — loses every
// way in at once, here: its logins on every browser and app, every AI
// connection it holds (MCP tokens, agent connections, apps connected over
// OAuth) with what each made, its personal access tokens, the app passwords
// programs outside Leafen log in with, and what was
// still on its way to becoming one of these — device codes not used yet,
// connection codes, OAuth codes, the links mailed to reset its password or
// confirm its address, and an agent's request to connect or a browser's to be
// signed in that it allowed but nobody picked up yet. An
// account turned on again, or its suspension lifted, starts with none of
// them: its person signs in and connects again, as nothing kept from before
// could know who holds it now. An address proven by its owner ends them too
// (account_email_proof.go). The account's own password change or reset by
// mail, and signing out everywhere, end its logins alone (account_password.go,
// auth_email.go), the first two its other reset links too
// (endPasswordResetLinks).
//
// Things the account made for a workspace rather than itself — an internal
// connection's token, an app's short delegation — stop while the account
// can't act (accountMayAct) and aren't ended here.

// endAccountAccess ends everything that lets the account in, and answers how
// many logins ended.
func endAccountAccess(app core.App, userID string) (int64, error) {
	return endAccountsAccess(app, []string{userID})
}

// accountsAccessWindow is how many accounts one statement of each kind ends.
const accountsAccessWindow = 500

// endAccountsAccess ends everything that lets each of the accounts in, as
// endAccountAccess does one's, with one statement of each kind for a window
// of them and what follows the change told once (single sign-on required of
// an organization's members ended each member's access in turn, some ten
// statements a member in the one write that saved it), and answers how many
// logins ended.
func endAccountsAccess(app core.App, userIDs []string) (int64, error) {
	if len(userIDs) == 0 {
		return 0, nil
	}
	now := time.Now().UTC().UnixMilli()
	var ended int64
	connected := false
	for start := 0; start < len(userIDs); start += accountsAccessWindow {
		window := userIDs[start:min(start+accountsAccessWindow, len(userIDs))]
		owners, _ := json.Marshal(window)
		params := dbx.Params{"owners": string(owners), "now": now}
		logins, err := endSignIns(app, `[[owner_id]] IN (SELECT [[value]] FROM json_each({:owners}))`, dbx.Params{"owners": string(owners)})
		if err != nil {
			return 0, err
		}
		ended += logins
		for _, statement := range []string{
			`UPDATE {{leafen_notion_personal_access_tokens}} SET [[status]] = 'revoked', [[revoked_at]] = {:now}, [[updated_at]] = {:now}
				WHERE [[creator_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[status]] = 'active'`,
			// An app password is taken back as its person takes it back, its row gone: kept, it let the program in again
			// once the account was on.
			`DELETE FROM {{leafen_app_passwords}} WHERE [[user_id]] IN (SELECT [[value]] FROM json_each({:owners}))`,
			`DELETE FROM {{leafen_service_app_passwords}} WHERE [[user_id]] IN (SELECT [[value]] FROM json_each({:owners}))`,
			`DELETE FROM {{leafen_account_device_codes}} WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[used_at]] = 0`,
			`DELETE FROM {{leafen_mcp_connection_codes}} WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[used_at]] = 0`,
			`DELETE FROM {{leafen_mcp_oauth_authorizations}} WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners}))`,
			`UPDATE {{leafen_mcp_device_connections}} SET [[status]] = 'declined', [[decided_at]] = {:now}
				WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[status]] = 'approved'`,
			`UPDATE {{leafen_agent_sign_in_requests}} SET [[status]] = 'declined', [[decided_at]] = {:now}
				WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[status]] = 'approved'`,
		} {
			if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return 0, err
			}
		}
		if err := endAuthMessages(app, `[[user_id]] IN (SELECT [[value]] FROM json_each({:owners}))`, dbx.Params{"owners": string(owners)}); err != nil {
			return 0, err
		}
		some, err := endAccountsConnections(app, params)
		if err != nil {
			return 0, err
		}
		connected = connected || some
	}
	// Their open screens and sockets hear it once the change commits (endSignIns).
	if connected {
		notifyMCPCredentialRegistryAfterCommit(app)
	}
	return ended, nil
}

// endAccountsConnections ends every AI connection the window's accounts
// (`owners`) hold, and what each made, and says whether there were any.
func endAccountsConnections(app core.App, params dbx.Params) (bool, error) {
	connections := []string{}
	if err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_mcp_connections}}
		WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[revoked_at]] = 0`).
		Bind(params).Column(&connections); err != nil {
		return false, err
	}
	if len(connections) == 0 {
		return false, nil
	}
	now := params["now"].(int64)
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_mcp_connections}} SET [[revoked_at]] = {:now}, [[retire_after]] = {:retireAfter}
		WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:owners})) AND [[revoked_at]] = 0
	`).Bind(dbx.Params{
		"owners": params["owners"], "now": now, "retireAfter": now + int64(mcpCredentialRetentionMilliseconds),
	}).Execute(); err != nil {
		return false, err
	}
	return true, revokeConnectionChildren(app, connections, now)
}
