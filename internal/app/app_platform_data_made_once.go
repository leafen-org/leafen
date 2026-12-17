package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What an app's data run makes — a place's teamspace and root page, a
// person's root page, a step's database, view or pages — is made by a call
// of its own and recorded after (leafen_app_data, leafen_app_person_data). A
// run stopped between the two — the record refused, the server stopped —
// left the thing made with nothing saying so, and the next run made it
// again: one more shared root page in the app's teamspace, one more
// database under a person's root page, at each try. A person's root page,
// sent under one request ID always, came back as made, but only while its
// title read the same: their language changed in between, the request was
// refused as another one, and their data was never made. So each is made
// under an identity taken from what it is for, and a run after one cut
// short finds what that one made, as it was named then, and makes no more.

// appDataRequestID is the request ID a native creation of an app's data
// run is sent with: one for what it makes — the install, the tenancy, the
// person whose own data it is ("" for the shared) and the thing's key.
func appDataRequestID(prefix string, install storedAppInstall, tenancyKey, userID, key string) string {
	digest := sha256.Sum256([]byte(install.ID + "\x00" + tenancyKey + "\x00" + userID + "\x00" + key))
	return prefix + hex.EncodeToString(digest[:12])
}

// appDataPageMadeBefore is the page a creation sent as actorID with
// requestID made in the workspace, while it is there: found by the
// creation's receipt, as titled then or since — the title a run sends
// follows the person's language and the app's name, which may have changed
// in between, and the same request sent with another title is refused. One
// in another workspace — the app's workspace there deleted and made anew —
// isn't this one's.
func appDataPageMadeBefore(app core.App, actorID, workspaceID, requestID string) (string, error) {
	var pageID string
	err := app.DB().NewQuery(`SELECT [[r]].[[page]] FROM {{leafen_mutation_receipts}} [[r]]
		JOIN {{leafen_pages}} [[p]] ON [[p]].[[id]] = [[r]].[[page]] AND [[p]].[[workspace]] = {:workspace}
		WHERE [[r]].[[owner]] = {:actor} AND [[r]].[[mutation_id]] = {:request} LIMIT 1`).
		Bind(dbx.Params{"actor": actorID, "workspace": workspaceID, "request": requestID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return pageID, err
}

// appDataTeamspaceMadeBefore is the teamspace a creation sent as actorID
// with requestID made in the workspace, while it is there, named then or
// since, as appDataPageMadeBefore finds a page.
func appDataTeamspaceMadeBefore(app core.App, actorID, workspaceID, requestID string) (string, error) {
	var teamspaceID string
	err := app.DB().NewQuery(`SELECT [[t]].[[id]] FROM {{leafen_teamspace_mutation_receipts}} [[r]]
		JOIN {{leafen_teamspaces}} [[t]] ON [[t]].[[id]] = json_extract([[r]].[[response_json]], '$.teamspaceId')
			AND [[t]].[[workspace_id]] = [[r]].[[workspace_id]]
		WHERE [[r]].[[actor_id]] = {:actor} AND [[r]].[[workspace_id]] = {:workspace} AND [[r]].[[request_id]] = {:request} LIMIT 1`).
		Bind(dbx.Params{"actor": actorID, "workspace": workspaceID, "request": requestID}).Row(&teamspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return teamspaceID, err
}

// appDataMadeFor is what a session's steps are made for: the install's
// version, the tenancy and the person whose own data they are ("" for the
// shared). A new version's step is one of its own: one a version dropped,
// its data put in the trash, and a later one took back is made anew.
func appDataMadeFor(install storedAppInstall, tenancyKey, userID string) string {
	return strings.Join([]string{install.ID, install.PackageHash, tenancyKey, userID}, "\x00")
}

// appDataStepTools are the MCP tools a setup step's tool is a call of.
var appDataStepTools = map[string]string{
	appDataToolDatabase: "notion-create-database", appDataToolView: "notion-create-view", appDataToolPages: "notion-create-pages",
}

// stepCall is the context a step's MCP call runs in: keyed as an agent's
// call given an idempotency key (mcp_tool_idempotency.go), by what the
// session makes things for, the step and its arguments, so the step sent
// again after its record was lost answers with what it made. Arguments
// that read otherwise since — the person's language changed in between —
// are a creation of their own, as an agent's call with other arguments is.
func (session appDataSession) stepCall(step appDataStep, args json.RawMessage) context.Context {
	if session.madeFor == "" {
		return session.mcp
	}
	digest := sha256.Sum256([]byte("leafen:app-data-step:v1\x00" + session.madeFor + "\x00" + step.Key + "\x00" + string(args)))
	return context.WithValue(session.mcp, mcpIdempotencyContextKey{}, mcpIdempotentCall{
		tool: appDataStepTools[step.Tool], seed: hex.EncodeToString(digest[:16]),
	})
}
