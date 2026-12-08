package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A connection's row in its person's list says where its organizations'
// key policy refuses its key now, as Leafen's API and MCP refuse it there
// (organization_key_policy_reach.go), and what is left to do: a key that
// lives past the policy's days is made within them by connecting again,
// and one where keys are turned off works again once they are allowed.
// Before, a year's key under a policy of 30 days showed its end a year off
// and its last use, as if it worked. An OAuth connection's end is its
// refresh token's within the policy's days.

// mcpConnectionListKeyRefusals are the words the list gives a refusal, and
// every list of keys (keyListRefusalWord).
const (
	mcpConnectionListRefusedKeysOff = "keysOff"
	mcpConnectionListRefusedKeyDays = "keyDays"
)

// markMCPConnectionListHeld marks an active connection's workspaces where it
// can't work: those whose administrators haven't approved this kind of
// connection (markMCPConnectionListBlocked), and those whose organizations'
// key policy refuses its key.
func markMCPConnectionListHeld(app core.App, item *mcpConnectionListItem, row storedMCPConnectionListRow, principalID string,
	organizations map[string]string) error {
	if err := markMCPConnectionListBlocked(app, item, row.OAuthClientID, principalID, organizations); err != nil {
		return err
	}
	connection := storedMCPConnection{Created: row.Created, TokenMadeAt: row.TokenMadeAt, TokenExpiresAt: row.TokenExpiresAt,
		OAuthClientID: row.OAuthClientID}
	refused, refreshEnds, err := keyPolicyRefusalsOf(app, connection, row.RefreshExpiresAt, item.WorkspaceIDs)
	if err != nil {
		return err
	}
	if row.OAuthClientID != "" && item.ExpiresAt != nil && refreshEnds > 0 && refreshEnds < *item.ExpiresAt {
		item.ExpiresAt = &refreshEnds
	}
	for index := range item.Workspaces {
		item.Workspaces[index].KeyRefusal = keyListRefusalWord(refused[item.Workspaces[index].ID])
	}
	return nil
}
