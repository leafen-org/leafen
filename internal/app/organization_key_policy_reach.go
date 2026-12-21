package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's key policy (user_key_policy.go) judges a key by its own
// life: from when it was last made — its connection's making, or its key's
// making anew on its page (mcp_token_settings.go) — to its end; the one a
// refresh left working for a while, by its own (key_refresh_left.go). The policy
// says it holds every key of its workspaces, those made before it changed
// too, and one judgment holds a key on every way in: an API call in one of
// those workspaces is refused (userKeyPolicyDenial); Leafen's MCP holds the
// key out of them, as it does a workspace whose organization doesn't
// approve the agent (filterMCPClientApprovedWorkspaces) — a file upload
// address it gave too —, and a key left reaching none is refused, its
// answer saying why (mcpKeyPolicyRefusal);
// and the check a connect command makes of an entry it would keep says
// Leafen no longer takes it (checkOwnMCPConnection), so a new connection —
// its key made within the policy — goes in beside it. Before, Leafen's MCP
// left the policy out: a key of a year, made before its organization held
// keys to 30 days, was refused on the API and went on working on MCP.
//
// An OAuth connection — a chat app's connector, or an app granted the API —
// is a key of its person's too, held the same way: its key is its access
// token, made anew with its refresh token at every refresh and ending an
// hour later, so keys turned off refuse it on the API and MCP alike, and
// its refresh token is held to the policy's days as it is made — the life
// an administrator chose, for a connection its agent goes on using with
// nothing for its person to do (oauthRefreshHeld). Where no organization of
// its workspaces takes keys, a new one isn't made: its consent says why
// before its person allows it (mcpConsentStanding), its approval and code
// exchange refuse it, and a refresh is refused with the policy's reason.
// Before, none of this held it: with keys turned off a chat app connected,
// refreshed and worked on MCP, its refresh token living 180 days under a
// policy of 30, and an app's grant made 40 days before was refused on the
// API, its life counted from its connection's making.

// userKeyLife is the life of the key a call carries the policy judges: from
// when it was last made — its connection's making (Created), or later where
// its key was made anew — to its end (ExpiresAt); an OAuth connection's, its
// access token's (oauthAccessLife); one a refresh left working, its own
// (key_refresh_left.go).
func userKeyLife(app core.App, key userKeyAuthority) (int64, int64, error) {
	if key.ConnectionID == "" {
		return key.Created, key.ExpiresAt, nil
	}
	// An installed app's has no key: each call made for it is let for that
	// call, as an OAuth connection's access token is for its hour.
	if key.personApp() {
		madeAt, endsAt := oauthAccessLife(time.Now().Add(mcpOAuthAccessLifetime).UnixMilli())
		return madeAt, endsAt, nil
	}
	stored := storedMCPConnection{}
	err := app.DB().NewQuery(`SELECT [[token_hash]], [[token_made_at]], [[token_expires_at]], [[oauth_client_id]],
			[[previous_token_hash]], [[previous_token_made_at]], [[previous_token_expires_at]], [[previous_token_until]]
		FROM {{leafen_mcp_connections}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": key.ConnectionID}).One(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return key.Created, key.ExpiresAt, nil
	}
	if stored.OAuthClientID != "" {
		madeAt, endsAt := oauthAccessLife(stored.TokenExpiresAt)
		return madeAt, endsAt, err
	}
	madeAt, endsAt := storedPreviousKey(stored).lifeOf(key.presentedHash, stored.TokenHash, key.Created,
		max(key.Created, stored.TokenMadeAt), key.ExpiresAt)
	return madeAt, endsAt, err
}

// storedKeyLife is a stored connection's key's life, as userKeyLife reads it.
func storedKeyLife(connection storedMCPConnection) (int64, int64) {
	if connection.OAuthClientID != "" {
		return oauthAccessLife(connection.TokenExpiresAt)
	}
	return max(connection.Created, connection.TokenMadeAt), connection.TokenExpiresAt
}

// presentedKeyLife is the life of the key presented by its hash: its
// connection's key's, or the one a refresh left working's.
func presentedKeyLife(connection storedMCPConnection, presentedHash string) (int64, int64) {
	madeAt, endsAt := storedKeyLife(connection)
	return storedPreviousKey(connection).lifeOf(presentedHash, connection.TokenHash, connection.Created, madeAt, endsAt)
}

// storedPreviousKey is what a connection keeps of the key a refresh left working.
func storedPreviousKey(connection storedMCPConnection) refreshLeftKey {
	return refreshLeftKey{connection.PreviousTokenHash, connection.PreviousTokenMadeAt, connection.PreviousTokenExpiresAt,
		connection.PreviousTokenUntil}
}

// oauthAccessLife is the life of an OAuth connection's access token that
// ends at endsAt: made, with its refresh token, an hour before.
func oauthAccessLife(endsAt int64) (int64, int64) {
	return endsAt - mcpOAuthAccessLifetime.Milliseconds(), endsAt
}

// organizationKeyTaking keeps the workspaces whose organizations take a key
// made at madeAt that ends at expiresAt (0: never), and says why the first
// one that doesn't refuses it.
func organizationKeyTaking(app core.App, workspaceIDs []string, madeAt, expiresAt int64) ([]string, string, error) {
	denials, err := organizationKeyDenials(app, workspaceIDs, madeAt, expiresAt)
	if err != nil {
		return nil, "", err
	}
	taking := make([]string, 0, len(workspaceIDs))
	refusal := ""
	for _, workspaceID := range workspaceIDs {
		switch denial := denials[workspaceID]; {
		case denial == "":
			taking = append(taking, workspaceID)
		case refusal == "":
			refusal = denial
		}
	}
	return taking, refusal, nil
}

// organizationKeyDenials is, for each of these workspaces whose organization
// refuses a key made at madeAt that ends at expiresAt, why; their policies
// read at once (workspaceKeyPolicies).
func organizationKeyDenials(app core.App, workspaceIDs []string, madeAt, expiresAt int64) (map[string]string, error) {
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return nil, err
	}
	denials := map[string]string{}
	for workspaceID, policy := range policies {
		if denial := organizationUserKeyDenial(policy, madeAt, expiresAt); denial != "" {
			denials[workspaceID] = denial
		}
	}
	return denials, nil
}

// mcpKeyPolicyHolds holds an MCP connection's key presented by its hash
// out of the workspaces it would reach whose organizations refuse it: those
// left, and false when it reached some and none is left — the key refused,
// as an API call is.
func mcpKeyPolicyHolds(app core.App, connection storedMCPConnection, presentedHash string,
	approved []mcpGovernanceWorkspace) ([]mcpGovernanceWorkspace, bool, error) {
	held, _, reached, err := mcpKeyPolicyReach(app, connection, presentedHash, approved, approved)
	return held, reached, err
}

// mcpKeyPolicyReach is mcpKeyPolicyHolds over the approved workspaces, with
// why the policy refuses the key in each of the given ones (scoped) whose
// organization refuses it — those its client approval holds out of too —,
// for the lists of its workspaces to say beside the ones they list
// (notReachedWorkspaces): left out unsaid, an agent couldn't tell why a
// workspace its person gave it is missing.
func mcpKeyPolicyReach(app core.App, connection storedMCPConnection, presentedHash string,
	scoped, approved []mcpGovernanceWorkspace) ([]mcpGovernanceWorkspace, map[string]string, bool, error) {
	refused := map[string]string{}
	if len(approved) == 0 {
		return approved, refused, true, nil
	}
	madeAt, endsAt := presentedKeyLife(connection, presentedHash)
	scopedIDs := make([]string, 0, len(scoped))
	for _, workspace := range scoped {
		scopedIDs = append(scopedIDs, workspace.ID)
	}
	refused, err := organizationKeyDenials(app, scopedIDs, madeAt, endsAt)
	if err != nil {
		return nil, nil, false, err
	}
	held := make([]mcpGovernanceWorkspace, 0, len(approved))
	for _, workspace := range approved {
		if refused[workspace.ID] == "" {
			held = append(held, workspace)
		}
	}
	return held, refused, len(held) > 0, nil
}

// mcpKeyPolicyRefusal is why the organizations of the workspaces the MCP
// key token reaches refuse it, where they refuse it in all of them, or "".
func mcpKeyPolicyRefusal(app core.App, token string) string {
	stored := storedMCPConnection{}
	hash := mcpTokenHash(strings.TrimSpace(token))
	// dropped read: the refusal's words only; unread, the answer says the key no longer works
	if err := app.DB().NewQuery(`SELECT [[id]], [[created]], [[token_hash]], [[token_made_at]], [[token_expires_at]], [[oauth_client_id]],
			[[previous_token_hash]], [[previous_token_made_at]], [[previous_token_expires_at]], [[previous_token_until]]
		FROM {{leafen_mcp_connections}} WHERE ([[token_hash]] = {:hash}
				OR ` + partialIndexKey(`[[previous_token_hash]]`, ` = {:hash}`) + ` AND [[previous_token_until]] > {:now})
			AND [[revoked_at]] = 0 AND ([[token_expires_at]] = 0 OR [[token_expires_at]] > {:now})`).
		Bind(dbx.Params{"hash": hash, "now": time.Now().UnixMilli()}).One(&stored); err != nil {
		return ""
	}
	workspaceIDs, err := loadMCPConnectionWorkspaces(app, stored.ID)
	// dropped read: as above, words only
	if err != nil || len(workspaceIDs) == 0 {
		return ""
	}
	madeAt, endsAt := presentedKeyLife(stored, hash)
	taking, refusal, err := organizationKeyTaking(app, workspaceIDs, madeAt, endsAt)
	// dropped read: as above, words only
	if err != nil || len(taking) > 0 {
		return ""
	}
	return refusal
}

// ownMCPConnectionPolicyRefusal is why the organization of a workspace the
// key reaches refuses it, for the check of a connection a connect command
// would keep, or "".
func ownMCPConnectionPolicyRefusal(app core.App, key userKeyAuthority) (string, error) {
	madeAt, endsAt, err := userKeyLife(app, key)
	if err != nil {
		return "", err
	}
	_, refusal, err := organizationKeyTaking(app, key.WorkspaceIDs, madeAt, endsAt)
	if refusal != "" {
		refusal += " Leafen no longer takes this key. " + keyPolicyRefusalNext(refusal)
	}
	return refusal, err
}

// keyPolicyRefusalNext says what a key the policy refuses leaves its agent
// to do: connect again, the new key made within the policy — once keys are
// allowed, where the organization allows none.
func keyPolicyRefusalNext(refusal string) string {
	if refusal == organizationKeysOffDenial {
		return "Connecting again works once the organization's key policy allows keys. Left to do: a line to your person that " +
			"their organization doesn't allow keys now."
	}
	return "A new connection's key is made within what it allows."
}

// oauthGrantRefusal is why no organization of these workspaces takes an
// OAuth connection's key made at now — they all turned keys off —, or ""
// where one does: one that doesn't is held out of at each call, as for
// every key.
func oauthGrantRefusal(app core.App, workspaceIDs []string, now int64) (string, error) {
	if len(workspaceIDs) == 0 {
		return "", nil
	}
	madeAt, endsAt := oauthAccessLife(now + mcpOAuthAccessLifetime.Milliseconds())
	taking, refusal, err := organizationKeyTaking(app, workspaceIDs, madeAt, endsAt)
	if err != nil || len(taking) > 0 {
		return "", err
	}
	return refusal, nil
}

// oauthRefreshHeld is when an OAuth connection's refresh token, made at
// madeAt to end at endsAt, ends within the fewest days the organizations of
// its workspaces that take keys hold keys to; refused, and why, where none
// takes them or that end has passed. An agent's of a person in no
// workspace no organization holds: it lasts its own life.
func oauthRefreshHeld(app core.App, workspaceIDs []string, madeAt, endsAt int64) (int64, string, error) {
	if len(workspaceIDs) == 0 {
		return endsAt, "", nil
	}
	accessMadeAt, accessEnds := oauthAccessLife(madeAt + mcpOAuthAccessLifetime.Milliseconds())
	taking, refusal, err := organizationKeyTaking(app, workspaceIDs, accessMadeAt, accessEnds)
	if err != nil || len(taking) == 0 {
		return 0, refusal, err
	}
	held, err := mcpTokenHeldExpiry(app, taking, madeAt, endsAt)
	if err != nil || held > time.Now().UnixMilli() {
		return held, "", err
	}
	days, err := organizationKeyMaxDays(app, taking)
	return 0, organizationKeyDaysDenial(days), err
}

// keyPolicyRefusalsOf is, for each of these workspaces of a connection, why
// its organization's key policy refuses the connection's key there now — as
// its calls are refused there —, none where it takes it; and, for an OAuth
// connection renewable until refreshEndsAt, when its refresh token ends
// within the policy's days, every workspace refused once that has passed.
// The person's list of connections says so (mcp_connection_list_key_policy.go).
func keyPolicyRefusalsOf(app core.App, connection storedMCPConnection, refreshEndsAt int64,
	workspaceIDs []string) (map[string]string, int64, error) {
	taking := []string{}
	madeAt, endsAt := storedKeyLife(connection)
	refused, err := organizationKeyDenials(app, workspaceIDs, madeAt, endsAt)
	if err != nil {
		return nil, 0, err
	}
	for _, workspaceID := range workspaceIDs {
		if refused[workspaceID] == "" {
			taking = append(taking, workspaceID)
		}
	}
	if connection.OAuthClientID == "" || len(taking) == 0 || refreshEndsAt == 0 {
		return refused, refreshEndsAt, nil
	}
	issuedAt, _ := oauthAccessLife(connection.TokenExpiresAt)
	held, refusal, err := oauthRefreshHeld(app, taking, issuedAt, refreshEndsAt)
	for _, workspaceID := range taking {
		if refusal != "" {
			refused[workspaceID] = refusal
		}
	}
	return refused, held, err
}
