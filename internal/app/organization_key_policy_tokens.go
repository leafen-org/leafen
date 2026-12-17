package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's key policy (user_key_policy.go) — keys allowed or not,
// and how soon a key must end — reaches every key its workspaces take: an
// agent's key, an MCP token, and the workspace's Notion-compatible tokens,
// an API token connection's (notion_internal_connections.go) and a
// personal access token (personal_access_tokens.go). The policy reads "every
// key of this organization's workspaces", so an administrator who holds keys
// to 30 days finds no token there living a year, or for ever. One rule
// decides each: organizationKeyDenialOf as a token is used, notionTokenHeldExpiry
// as one is made or made again — made within the policy's days rather than
// refused, so making one is as before. Without a policy an API token
// connection's token doesn't end.
//
// A Notion-compatible integration a person connects by OAuth, as a Notion
// public integration (notion_oauth_*.go), is a key of its workspace too,
// held as an OAuth connection of Leafen's own is
// (organization_key_policy_reach.go): its key is its access token, made
// with its refresh token and ending an hour later, so keys turned off refuse
// it, and its refresh token lives no longer than the policy's days from its
// making — an integration in use goes on refreshing with nothing for its
// person to do. Where keys are turned off its consent says so before its
// person allows it (notionOAuthKeysOffWorkspaces), allowing it is refused,
// its code exchange and refresh are answered invalid_grant with the
// policy's reason, and it is sent no webhook events meanwhile
// (notionGrantKeyHeld), as an API token connection the policy refuses
// isn't. Before, none of this held it: with keys turned off a member
// connected one, and it refreshed, called the API and was sent its
// webhooks, its refresh token living 180 days under a policy of 30.

const dayMillis = int64(24 * time.Hour / time.Millisecond)

// organizationKeyDenialOf says why the organizations of these workspaces
// refuse a key made at created that ends at expiresAt (0: never), or nothing.
func organizationKeyDenialOf(app core.App, workspaceIDs []string, created, expiresAt int64) (string, error) {
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return "", err
	}
	for _, workspaceID := range workspaceIDs {
		if policy, ok := policies[workspaceID]; ok {
			if denial := organizationUserKeyDenial(policy, created, expiresAt); denial != "" {
				return denial, nil
			}
		}
	}
	return "", nil
}

// workspaceKeyPolicies is the key policy of each of these workspaces'
// organizations, by workspace, read in one statement however many there are:
// a workspace in none, or gone, has none here, and an organization that set
// none has the default. Each workspace's organization and then its policy, a
// statement apart, were 418 statements for a key reaching 209 workspaces,
// read again at every call an app made as its person, every MCP call, every
// list of connections.
func workspaceKeyPolicies(app core.App, workspaceIDs []string) (map[string]organizationUserKeyPolicy, error) {
	policies := make(map[string]organizationUserKeyPolicy, len(workspaceIDs))
	if len(workspaceIDs) == 0 {
		return policies, nil
	}
	encoded, err := json.Marshal(workspaceIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		WorkspaceID string `db:"id"`
		Set         bool   `db:"policy_set"`
		KeysAllowed int    `db:"keys_allowed"`
		MaxScope    string `db:"max_scope"`
		MaxDays     int    `db:"max_days"`
		GuestAgents int    `db:"guest_agents"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[workspace]].[[id]], [[policy]].[[organization_id]] IS NOT NULL AS [[policy_set]],
			COALESCE([[policy]].[[keys_allowed]], 1) AS [[keys_allowed]], COALESCE([[policy]].[[max_scope]], '') AS [[max_scope]],
			COALESCE([[policy]].[[max_days]], 0) AS [[max_days]], COALESCE([[policy]].[[guest_agents]], 1) AS [[guest_agents]]
		FROM {{leafen_workspaces}} [[workspace]]
		LEFT JOIN {{leafen_organization_user_key_policies}} [[policy]] ON [[policy]].[[organization_id]] = [[workspace]].[[organization]]
		WHERE [[workspace]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[workspace]].[[organization]] != ''`).
		Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		policy := defaultOrganizationUserKeyPolicy
		if row.Set {
			policy = organizationUserKeyPolicy{KeysAllowed: row.KeysAllowed == 1, MaxScope: row.MaxScope, MaxDays: row.MaxDays,
				GuestAgents: row.GuestAgents == 1}
		}
		policies[row.WorkspaceID] = policy
	}
	return policies, nil
}

// workspaceOrganizationOf is the organization a workspace is in, or "".
func workspaceOrganizationOf(app core.App, workspaceID string) (string, error) {
	var organizationID string
	err := app.DB().NewQuery(`SELECT [[organization]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": workspaceID}).Row(&organizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return organizationID, err
}

// notionTokenHeldExpiry is when a Notion-compatible token of the workspace
// made at created ends: expiresAt (0: never) or, where its organization
// holds keys to fewer days, sooner — or a refusal where it allows no keys.
func notionTokenHeldExpiry(app core.App, workspaceID string, created, expiresAt int64) (int64, error) {
	policies, err := workspaceKeyPolicies(app, []string{workspaceID})
	if err != nil {
		return 0, err
	}
	policy, ok := policies[workspaceID]
	if !ok {
		return expiresAt, nil
	}
	if !policy.KeysAllowed {
		return 0, userKeyPolicyError{organizationKeysOffDenial}
	}
	if held := created + int64(policy.MaxDays)*dayMillis; policy.MaxDays > 0 && (expiresAt == 0 || held < expiresAt) {
		return held, nil
	}
	return expiresAt, nil
}

// notionTokenRefusalRequestKey keeps why a request's Notion-compatible token
// was refused by its organization's policy, for the answer to say
// (notionUnauthorized): its person makes it again, within the policy.
const notionTokenRefusalRequestKey = "leafenNotionTokenRefusal"

// notionTokenPolicyRefuses says whether the workspace's organization
// refuses a token made at created that ends at expiresAt, keeping why.
func notionTokenPolicyRefuses(event *core.RequestEvent, workspaceID string, created, expiresAt int64) (bool, error) {
	denial, err := organizationKeyDenialOf(event.App, []string{workspaceID}, created, expiresAt)
	if err != nil {
		return true, err
	}
	if denial != "" {
		event.Set(notionTokenRefusalRequestKey, denial)
	}
	return denial != "", nil
}

// notionTokenRefusalOf is why the request's token was refused by policy, or "".
func notionTokenRefusalOf(event *core.RequestEvent) string {
	denial, _ := event.Get(notionTokenRefusalRequestKey).(string)
	return denial
}

// notionOAuthRefreshTaken is when a Notion-compatible integration's refresh
// token, made at madeAt to end at endsAt, ends within its workspace's
// organization's key policy, or why the policy refuses it: keys turned
// off, or its held end passed.
func notionOAuthRefreshTaken(app core.App, workspaceID string, madeAt, endsAt int64) (int64, string, error) {
	return oauthRefreshHeld(app, []string{workspaceID}, madeAt, endsAt)
}

// notionOAuthKeyPolicyFailure answers a code exchange or refresh its
// organization's key policy refuses, as OAuth answers a grant it won't
// take: invalid_grant, with why and what is left to do.
func notionOAuthKeyPolicyFailure(refusal string) error {
	next := "Its person connects it again for a refresh token within them."
	if refusal == organizationKeysOffDenial {
		next = "Its person connects it again once the organization allows keys."
	}
	return notionOAuthFailure(http.StatusBadRequest, "invalid_grant", refusal+" "+next)
}

// notionOAuthKeysOffWorkspaces are those of the person's workspaces whose
// organizations turned keys off, where no integration of theirs connects:
// its consent says so for the workspace chosen.
func notionOAuthKeysOffWorkspaces(app core.App, personID string, now int64) ([]string, error) {
	reached, err := userKeyPersonWorkspaces(app, personID)
	if err != nil {
		return nil, err
	}
	off := []string{}
	for _, workspaceID := range reached {
		refusal, err := oauthGrantRefusal(app, []string{workspaceID}, now)
		if err != nil {
			return nil, err
		}
		if refusal != "" {
			off = append(off, workspaceID)
		}
	}
	return off, nil
}

// notionGrantKeyHeld says whether a Notion-compatible connection's key
// stands under its organization's key policy now, for its webhooks, which
// are sent while it does: an API token connection's token
// (internalConnectionTokenHeld), an integration's access token made now.
func notionGrantKeyHeld(app core.App, grant storedNotionOAuthGrant) bool {
	if strings.HasPrefix(grant.ClientID, internalConnectionClientPrefix) {
		return internalConnectionTokenHeld(app, grant)
	}
	refusal, err := oauthGrantRefusal(app, []string{grant.WorkspaceID}, time.Now().UnixMilli())
	return err == nil && refusal == "" // dropped read: unread, the connection isn't sent this event — never one it may not see
}
