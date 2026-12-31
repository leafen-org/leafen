package app

import (
	"errors"
	"math"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's key — made on the settings' or the developer page, traded for
// a one-time code, or made for an agent that asked from its computer — has
// a life, as a personal access token does: 7, 30, 90 or 180 days or a
// year, chosen as it is made, a year unless chosen — or none ("never", the
// last choice): a key that works until its person disconnects it, as an
// API token connection's doesn't expire. An organization of its
// workspaces that holds keys to a shorter life holds it to that, a key of
// no end too. Before it ends its person hears of it in their inbox and its
// agent in its answers (mcp_token_expiry_notice.go); making its key again
// on its page gives the new key the same life from then, none for one that
// had none — the life its person last chose (mcpKeyLifeFrom). An OAuth
// connection's access token keeps its own short life,
// renewed by its refresh token while the agent goes on using it
// (mcp_oauth_tokens.go).

const (
	// mcpTokenDefaultLifetime is a key's life when none is chosen.
	mcpTokenDefaultLifetime = "1y"
	// mcpTokenLifetimeNever is the life of a key that doesn't end.
	mcpTokenLifetimeNever = "never"
	// mcpTokenNeverDays stands for that life where days are kept for a
	// key's: no count of days is this many.
	mcpTokenNeverDays = math.MaxInt32
)

var errMCPTokenLifetime = errors.New("unknown key lifetime")

// mcpTokenLifetimeDays are the days a one-time code, or an agent's request
// its person allowed, keeps for the life its key will have
// (leafen_mcp_connection_codes.expires_in_days,
// leafen_mcp_device_connections.key_days; 0 for the default).
var mcpTokenLifetimeDays = map[string]int{"7d": 7, "30d": 30, "90d": 90, "180d": 180, "1y": 365,
	mcpTokenLifetimeNever: mcpTokenNeverDays}

func mcpTokenLifetimeKnown(lifetime string) bool {
	_, known := mcpTokenLifetimeDays[lifetime]
	return lifetime == "" || known
}

// mcpTokenLifetimeProblem is why a key can't be given the life asked for.
const mcpTokenLifetimeProblem = "expiresIn is 7d, 30d, 90d, 180d, 1y or " + mcpTokenLifetimeNever + ", or left out"

// mcpConnectionProblem is why a token can't be made as asked.
func mcpConnectionProblem(input mcpConnectionInput, workspaceIDs []string) string {
	switch {
	case reservedConnectionRequest(input.RequestID):
		return "requestId starts with a word the server keeps for its own: give another"
	case len(workspaceIDs) == 0:
		return "workspaceIds is empty: the ID of the workspace the token is for"
	}
	return firstNonempty(newIDProblem("requestId", input.RequestID, maxMCPConnectionRequestIDRunes),
		textFieldProblem("clientName", input.ClientName, 255, true), mcpTokenLifetimeProblem)
}

// mcpTokenLifetimeOfDays is the life a code's days stand for.
func mcpTokenLifetimeOfDays(days int) string {
	for lifetime, count := range mcpTokenLifetimeDays {
		if count == days {
			return lifetime
		}
	}
	return ""
}

// mcpTokenExpiry is when a key made at created with this life ("" for the
// default) ends: its life, or sooner when an organization of its
// workspaces holds keys to fewer days; 0 for one that doesn't end.
func mcpTokenExpiry(app core.App, workspaceIDs []string, created int64, lifetime string) (int64, error) {
	if lifetime == "" {
		lifetime = mcpTokenDefaultLifetime
	}
	if _, known := mcpTokenLifetimeDays[lifetime]; !known {
		return 0, errMCPTokenLifetime
	}
	expires := int64(0)
	if grow, ends := personalAccessTokenLifetimes[lifetime]; ends {
		expires = grow(time.UnixMilli(created)).UnixMilli()
	}
	return mcpTokenHeldExpiry(app, workspaceIDs, created, expires)
}

// mcpKeyLifeFrom is when a key's life counts from: its connection's making
// (created), its key's making anew on its page (tokenMadeAt), or later where
// a kept key was held to the life its person chose for what it was kept in
// place of (lifeFrom, mcp_connection_kept_code.go) — the life its key made
// again on its page takes again, and the one its end is told of within
// (mcp_token_expiry_notice.go). Before, a year's key held to 7 days on its
// 100th day was made again for 107 days, and told of its end a week ahead as
// a long-lived key. mcpKeyLifeFromSQL is the same for a row of
// leafen_mcp_connections.
func mcpKeyLifeFrom(created, tokenMadeAt, lifeFrom int64) int64 {
	return max(created, tokenMadeAt, lifeFrom)
}

const mcpKeyLifeFromSQL = `MAX([[created]], [[token_made_at]], [[key_life_from]])`

// mcpTokenRenewedExpiry is when a key made again now ends: the life the key
// it replaces had, from now — none for one that had none —, within its
// organizations' days.
func mcpTokenRenewedExpiry(app core.App, workspaceIDs []string, madeAt, expiresAt, now int64) (int64, error) {
	switch {
	case expiresAt == 0:
		return mcpTokenExpiry(app, workspaceIDs, now, mcpTokenLifetimeNever)
	case expiresAt <= madeAt:
		return mcpTokenExpiry(app, workspaceIDs, now, "")
	}
	return mcpTokenHeldExpiry(app, workspaceIDs, now, now+(expiresAt-madeAt))
}

// mcpTokenHeldExpiry is a key's end from `from` within the fewest days an
// organization of its workspaces holds keys to: the sooner of the two, and
// theirs for a key of no end (0).
func mcpTokenHeldExpiry(app core.App, workspaceIDs []string, from, expires int64) (int64, error) {
	days, err := organizationKeyMaxDays(app, workspaceIDs)
	if err != nil {
		return 0, err
	}
	if held := from + int64(days)*24*int64(time.Hour/time.Millisecond); days > 0 && (expires == 0 || held < expires) {
		expires = held
	}
	return expires, nil
}

// organizationKeyMaxDays is the fewest days the organizations of these
// workspaces give a key, or 0 when none holds keys to a life.
func organizationKeyMaxDays(app core.App, workspaceIDs []string) (int, error) {
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return 0, err
	}
	shortest := 0
	for _, policy := range policies {
		if policy.MaxDays > 0 && (shortest == 0 || policy.MaxDays < shortest) {
			shortest = policy.MaxDays
		}
	}
	return shortest, nil
}
