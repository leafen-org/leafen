package app

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every list of keys says where its organization's key policy refuses one
// now, as the key is refused where it is used (organization_key_policy_reach.go,
// organization_key_policy_tokens.go), and so do the pages a list sends a
// person to, to make a key again — an API token connection's and an MCP
// token's or agent connection's — and the screen says what is left to do:
// keys turned off, it works again once they are allowed; a key living past
// the policy's days, a new one made within them. A person's agent
// connections (mcp_connection_list_key_policy.go) and a workspace's: its
// agent keys, its Notion-compatible connections — an API token connection's
// token, an integration's refresh token — and its personal access tokens.
// Before, only the person's agent list said so: with keys turned off the
// settings' connections, the developer tools' connections and tokens, and the
// owner's lists showed each as working, as if nothing held them; then the
// lists said so and sent a person to the key's page, which said nothing.

// keyListRefusalWord is the word a list gives a key policy's denial:
// "keysOff", "keyDays", or "" where none refuses the key.
func keyListRefusalWord(denial string) string {
	switch {
	case denial == "":
		return ""
	case denial == organizationKeysOffDenial:
		return mcpConnectionListRefusedKeysOff
	default:
		return mcpConnectionListRefusedKeyDays
	}
}

// notionTokenListRefusal is the word for a Notion-compatible token of the
// workspace made at madeAt that ends at endsAt (0: never) — a personal access
// token's, an API token connection's — as its calls are refused
// (notionTokenPolicyRefuses); none for a token past its end, which its end
// stops, not the policy.
func notionTokenListRefusal(app core.App, workspaceID string, madeAt, endsAt int64) (string, error) {
	if endsAt > 0 && endsAt <= time.Now().UnixMilli() {
		return "", nil
	}
	denial, err := organizationKeyDenialOf(app, []string{workspaceID}, madeAt, endsAt)
	return keyListRefusalWord(denial), err
}

// notionConnectionListRefusal is the word for a connection the settings'
// connections list: an API token connection's token, as above, or an
// integration's refresh token, as its refresh is refused
// (notionOAuthRefreshTaken) — keys turned off refuse its access token too.
func notionConnectionListRefusal(app core.App, workspaceID, grantID, clientID string) (string, error) {
	if connectionID, internal := strings.CutPrefix(clientID, internalConnectionClientPrefix); internal {
		token := struct {
			MadeAt    int64 `db:"token_made_at"`
			ExpiresAt int64 `db:"expires_at"`
		}{}
		err := app.DB().NewQuery(`SELECT [[token_made_at]], [[expires_at]] FROM {{leafen_notion_internal_connections}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": connectionID}).One(&token)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		return notionTokenListRefusal(app, workspaceID, token.MadeAt, token.ExpiresAt)
	}
	now := time.Now().UnixMilli()
	refresh := storedNotionOAuthRefreshToken{}
	err := app.DB().NewQuery(`SELECT [[created_at]], [[expires_at]] FROM {{leafen_notion_oauth_refresh_tokens}}
		WHERE [[grant_id]] = {:grantId} AND [[status]] = 'active' AND [[expires_at]] > {:now}
		ORDER BY [[created_at]] DESC LIMIT 1`).
		Bind(dbx.Params{"grantId": grantID, "now": now}).One(&refresh)
	if errors.Is(err, sql.ErrNoRows) {
		// None to refresh with: its access token, made now, as its calls are judged.
		refusal, err := oauthGrantRefusal(app, []string{workspaceID}, now)
		return keyListRefusalWord(refusal), err
	}
	if err != nil {
		return "", err
	}
	_, refusal, err := notionOAuthRefreshTaken(app, workspaceID, refresh.CreatedAt, refresh.ExpiresAt)
	return keyListRefusalWord(refusal), err
}

// internalConnectionAnswerOf is an API token connection as every answer of
// its own gives it — its list's row, which its page reads, and the answers
// of a change, its token made again or a signing key added or revoked on
// that page — with its signing keys, where its
// organization's key policy refuses its token now (notionTokenListRefusal),
// whether it set its end (internalConnectionExpiryHeld), and what it leaves
// the token a refresh would replace (revokeLaterBy).
func internalConnectionAnswerOf(app core.App, stored storedInternalConnection) (internalConnectionResponse, error) {
	answer := internalConnectionResponseOf(stored)
	keys, err := loadInternalConnectionSigningKeys(app, stored.ID, false)
	if err != nil {
		return answer, err
	}
	answer.SigningKeys = keys
	answer.internalConnectionRotationAnswer = internalConnectionRotationOf(stored, keys)
	refusal, err := notionTokenListRefusal(app, stored.WorkspaceID, stored.TokenMadeAt, stored.ExpiresAt)
	answer.KeyRefusal = refusal
	if err != nil {
		return answer, err
	}
	if answer.ExpiryHeld, err = internalConnectionExpiryHeld(app, stored); err != nil {
		return answer, err
	}
	left := refreshLeftKey{MadeAt: max(stored.CreatedAt, stored.TokenMadeAt), ExpiresAt: stored.ExpiresAt}
	answer.RevokeLaterBy, err = revokeLaterBy(app, []string{stored.WorkspaceID}, left, internalConnectionRevokeLaterMillis)
	answer.RevokeLaterBy = internalConnectionRevokeLaterByOwnEnd(answer.RevokeLaterBy, stored.ExpiresAt)
	return answer, err
}

// markMCPTokenKeyRefusals marks an MCP token's or agent connection's
// workspaces on its own page where their organizations' key policy refuses
// its key now, as its person's list marks them (markMCPConnectionListHeld):
// none once it has ended, as the list holds it no longer active; and, for a
// key made again on its page, what the policy leaves the key a refresh would
// replace (revokeLaterBy).
func markMCPTokenKeyRefusals(app core.App, view *mcpTokenSettingsView, stored storedMCPToken) error {
	workspaceIDs := make([]string, 0, len(view.Workspaces))
	for _, place := range view.Workspaces {
		workspaceIDs = append(workspaceIDs, place.ID)
	}
	if stored.OAuthClientID == "" {
		left := refreshLeftKey{MadeAt: max(stored.Created, stored.TokenMadeAt), ExpiresAt: stored.ExpiresAt}
		by, err := revokeLaterBy(app, workspaceIDs, left, mcpTokenRevokeLaterMillis)
		if err != nil {
			return err
		}
		view.RevokeLaterBy = by
	}
	ends := stored.ExpiresAt
	if stored.OAuthClientID != "" && stored.RefreshExpiresAt > 0 {
		ends = stored.RefreshExpiresAt
	}
	if ends > 0 && ends <= time.Now().UnixMilli() {
		return nil
	}
	connection := storedMCPConnection{Created: stored.Created, TokenMadeAt: stored.TokenMadeAt, TokenExpiresAt: stored.ExpiresAt,
		OAuthClientID: stored.OAuthClientID}
	refused, _, err := keyPolicyRefusalsOf(app, connection, stored.RefreshExpiresAt, workspaceIDs)
	if err != nil {
		return err
	}
	for index := range view.Workspaces {
		view.Workspaces[index].KeyRefusal = keyListRefusalWord(refused[view.Workspaces[index].ID])
	}
	return nil
}

// internalConnectionExpiryHeld says whether an API token connection's token
// ends where its organization's key policy holds keys to — its life the
// policy's days, as notionTokenHeldExpiry gives a token made or made again
// with a longer life or none —, for its page's line under the token to say
// the organization set it; one that ends within them, on the day its person
// chose, or that doesn't end, it doesn't. Within an hour of the days, for a
// day the clock moved.
func internalConnectionExpiryHeld(app core.App, stored storedInternalConnection) (bool, error) {
	if stored.ExpiresAt == 0 {
		return false, nil
	}
	days, err := organizationKeyMaxDays(app, []string{stored.WorkspaceID})
	if err != nil || days == 0 {
		return false, err
	}
	life, held, hour := stored.ExpiresAt-max(stored.CreatedAt, stored.TokenMadeAt), int64(days)*dayMillis, int64(time.Hour/time.Millisecond)
	return life >= held-hour && life <= held+hour, nil
}
