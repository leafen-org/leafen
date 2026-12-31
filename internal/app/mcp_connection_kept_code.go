package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A connection kept in place of a connection text's code: the text's
// commands, having found a connection of this Leafen's that already reaches
// what the code gives (agent_connect_reuse.go), send its code here with that
// connection's own key; the code must be its person's, unexpired, and give
// no workspace the connection doesn't reach — and one kept to pages, those
// pages alone, or the agent would go on reading every page its person kept
// it from (connectionReachesAsGiven). Nothing is traded: the code
// stays unused for any other agent the same text goes to. The life the
// person chose for the text's key holds the kept one: a key that would live
// longer than a key traded now ends when that one would, and one given no
// end by the text ends no more; the answer says so (2026-12-02: a shorter
// life chosen for a text left the agent's year-long key as it was). An
// agent's request its person allowed from its screen (its device_code)
// holds a connection the agent keeps in its place to the life the person
// chose there the same way, the request running out unused; and
// `leafen connect` the entry an agent keeps for it, at the life its
// question said (holdAgentEntryToLife, agent_connect_keep_entry.go). Each
// said its key's life, and a kept key that went on with its own end said
// otherwise (2026-12-08: a question that said "no expiry" left a kept
// year-long key as it was).

const (
	mcpOwnCodePath      = "/mcp/connections/current/code"
	mcpOwnCodeBodyBytes = 1024
)

type mcpOwnCodeInput struct {
	Code string `json:"code"`
	// DeviceCode, in place of Code, names an agent's request its person allowed.
	DeviceCode string `json:"device_code"`
}

type mcpOwnCodeView struct {
	Status     string                 `json:"status"`
	Workspaces []mcpWorkspaceListItem `json:"workspaces"`
	// When the kept key ends, where the text's chosen life ended it sooner.
	ExpiresAt int64  `json:"expiresAt,omitzero"`
	Message   string `json:"message"`
}

var errMCPOwnCodeBeyond = errors.New("This connection doesn't reach what the code gives: trade the code for a new " +
	"connection instead.")

var errMCPOwnCodeNarrower = errors.New("The code gives a connection kept to pages your person chose, and this one reaches others: " +
	"trade the code for a new connection, and work with that one for them.")

func registerMCPOwnCodeRoute(event *core.ServeEvent) {
	event.Router.POST(apiRoot+mcpOwnCodePath, keepOwnMCPConnectionForCode).Bind(requestBodyLimit(mcpOwnCodeBodyBytes))
}

// keepOwnMCPConnectionForCode keeps the request's connection in place of the
// connection the code would make.
func keepOwnMCPConnectionForCode(event *core.RequestEvent) error {
	key, answered, err := ownMCPConnectionKey(event)
	if answered {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(event.Request.Body, mcpOwnCodeBodyBytes+1))
	input := mcpOwnCodeInput{}
	if err != nil || len(body) > mcpOwnCodeBodyBytes || json.Unmarshal(body, &input) != nil {
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionCodeInvalid, "This connection code is wrong, used or expired.")
	}
	device := strings.TrimSpace(input.Code) == "" && strings.TrimSpace(input.DeviceCode) != ""
	if strings.TrimSpace(input.Code) == "" && !device {
		return refuseMissingInput(event, errorCodeMCPConnectionCodeInvalid, "code", "the connection code your person's screen gave you "+
			"(or device_code: your request to connect, which your person allowed).")
	}
	if !device && !validMCPConnectionCode(strings.TrimSpace(input.Code)) {
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionCodeInvalid, "This connection code is wrong, used or expired.")
	}
	shortened, endless := int64(0), false
	err = event.App.RunInTransaction(func(txApp core.App) error {
		now := time.Now().UnixMilli()
		given, days, err := keptCodeGives(txApp, input, device, key.OwnerID, now)
		if err != nil {
			return err
		}
		reached, err := loadMCPConnectionWorkspaces(txApp, key.ConnectionID)
		if err != nil {
			return err
		}
		if !connectionReachesAsGiven(key, reached, given) {
			if given.keptToPages() {
				return errMCPOwnCodeNarrower
			}
			return errMCPOwnCodeBeyond
		}
		shortened, endless, err = holdKeptKeyToCodeLife(txApp, key.ConnectionID, reached, days, now)
		return err
	})
	switch {
	case errors.Is(err, errMCPConnectionCodeInvalid) && device:
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionCodeInvalid,
			"This request to connect isn't one your person allowed, or it ran out or was used.")
	case errors.Is(err, errMCPConnectionCodeInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeMCPConnectionCodeInvalid, "This connection code is wrong, used or expired.")
	case errors.Is(err, errMCPOwnCodeBeyond), errors.Is(err, errMCPOwnCodeNarrower):
		return apiError(event, http.StatusForbidden, errorCodeMCPScopeDenied, err.Error())
	case err != nil:
		return mcpTokenSettingsFailure(event, err)
	}
	list, err := connectionWorkspaceList(event.App, key.ConnectionID)
	if err != nil {
		return mcpTokenSettingsFailure(event, err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	view := mcpOwnCodeView{Status: "kept", Workspaces: list,
		Message: "Kept: the connection you hold takes this text's place, so nothing was traded and the code stays unused."}
	what := "this text"
	if device {
		view.Message, what = "Kept: the connection you hold takes this request's place, so nothing was made, and the request runs out "+
			"unused.", "this connection"
	}
	view.ExpiresAt = shortened
	view.Message += keptKeyLifeWords(shortened, endless, what)
	return event.JSON(http.StatusOK, view)
}

// keptCodeGives reads what the code gives, unexpired and its person's —
// a connection text's, or (device) an agent's request its person allowed:
// what it gives, and the days its key's life keeps (0: the default).
func keptCodeGives(txApp core.App, input mcpOwnCodeInput, device bool, ownerID string, now int64) (connectionGiven, int, error) {
	stored := storedMCPConnectionCode{}
	query := `SELECT [[id]], [[owner_id]], [[workspace_ids]], [[expires_in_days]]
		FROM {{leafen_mcp_connection_codes}} WHERE [[code_hash]] = {:codeHash} AND [[expires_at]] > {:now}`
	code := input.Code
	if device {
		query = `SELECT [[id]], [[owner_id]], [[workspace_ids]], [[key_days]] AS [[expires_in_days]]
			FROM {{leafen_mcp_device_connections}} WHERE [[device_code_hash]] = {:codeHash} AND [[status]] = 'approved'
				AND [[expires_at]] > {:now}`
		code = input.DeviceCode
	}
	err := txApp.DB().NewQuery(query).Bind(dbx.Params{"codeHash": mcpTokenHash(strings.TrimSpace(code)), "now": now}).One(&stored)
	// Another account's code reads as a wrong one: it names nothing of theirs.
	if errors.Is(err, sql.ErrNoRows) || err == nil && stored.OwnerID != ownerID {
		return connectionGiven{}, 0, errMCPConnectionCodeInvalid
	}
	if err != nil {
		return connectionGiven{}, 0, err
	}
	given, err := connectionGivenOf(stored.WorkspaceIDs)
	return given, stored.ExpiresInDays, err
}

// keptKeyLifeWords say how a kept key's end changed for the life its person
// chose for what: sooner (ends), none (endless), or "" when it kept its own.
func keptKeyLifeWords(ends int64, endless bool, what string) string {
	switch {
	case ends > 0:
		return " Its key now ends at " + time.UnixMilli(ends).UTC().Format(time.RFC3339) +
			" (UTC), as the life your person chose for " + what + ", which is sooner than before."
	case endless:
		return " Its key no longer ends: your person chose no expiry for " + what + "; it works until they disconnect it."
	}
	return ""
}

// holdAgentEntryToLife holds the connection Claude Code keeps — its key sent
// as header — to the life `leafen connect --expires-in` chose, as a
// connection text's code holds the one its commands keep, and says how its
// end changed; nothing for a command that chose no life, which kept the
// entry without asking.
func holdAgentEntryToLife(app core.App, plan agentConnectPlan, header string) (string, error) {
	token, bearer := strings.CutPrefix(strings.TrimSpace(header), "Bearer ")
	if plan.Lifetime == "" || !bearer {
		return "", nil
	}
	var connectionID string
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_mcp_connections}}
		WHERE [[token_hash]] = {:hash} AND [[owner_id]] = {:owner} AND [[revoked_at]] = 0`).
		Bind(dbx.Params{"hash": mcpTokenHash(strings.TrimSpace(token)), "owner": plan.OwnerID}).Row(&connectionID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	ends, endless, err := holdEntryToLife(app, connectionID, plan.Lifetime)
	return keptKeyLifeWords(ends, endless, "this connection"), err
}

// holdEntryToLife holds a kept connection's key to lifetime ("" for the
// default) as a code of that life holds the one kept in its place.
func holdEntryToLife(app core.App, connectionID, lifetime string) (int64, bool, error) {
	ends, endless := int64(0), false
	err := app.RunInTransaction(func(txApp core.App) error {
		reached, err := loadMCPConnectionWorkspaces(txApp, connectionID)
		if err != nil {
			return err
		}
		ends, endless, err = holdKeptKeyToCodeLife(txApp, connectionID, reached, mcpTokenLifetimeDays[lifetime], time.Now().UnixMilli())
		return err
	})
	return ends, endless, err
}

// holdKeptKeyToCodeLife holds the kept connection's key to the life a key
// traded now for the code would have — the life the code keeps (0: the
// default), within its organizations' days: one that would end sooner ends
// then, and one the code gives no end — the person chose none for the text —
// ends no more; a key whose end changed counts its life from now
// (mcpKeyLifeFrom). It gives the new end, or 0 when the key keeps its own,
// and whether its end was lifted.
func holdKeptKeyToCodeLife(txApp core.App, connectionID string, workspaceIDs []string, days int, now int64) (int64, bool, error) {
	ends, err := mcpTokenExpiry(txApp, workspaceIDs, now, mcpTokenLifetimeOfDays(days))
	if err != nil {
		return 0, false, err
	}
	if ends == 0 {
		lifted, err := txApp.DB().NewQuery(`UPDATE {{leafen_mcp_connections}} SET [[token_expires_at]] = 0, [[key_life_from]] = {:now}
			WHERE [[id]] = {:id} AND [[token_expires_at]] <> 0`).Bind(dbx.Params{"id": connectionID, "now": now}).Execute()
		if err != nil {
			return 0, false, err
		}
		rows, err := lifted.RowsAffected()
		return 0, rows > 0, err
	}
	changed, err := txApp.DB().NewQuery(`UPDATE {{leafen_mcp_connections}} SET [[token_expires_at]] = {:ends}, [[key_life_from]] = {:now}
		WHERE [[id]] = {:id} AND ([[token_expires_at]] = 0 OR [[token_expires_at]] > {:ends})`).
		Bind(dbx.Params{"id": connectionID, "ends": ends, "now": now}).Execute()
	if err != nil {
		return 0, false, err
	}
	if rows, err := changed.RowsAffected(); err != nil || rows == 0 {
		return 0, false, err
	}
	return ends, false, nil
}
