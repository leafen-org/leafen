package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// The days an organization holds its members' keys to (user_key_policy.go)
// stand beside the person's connections, for each of their workspaces whose
// organization holds keys to fewer than a year: the settings offer a key's
// life within them and name the day it ends — an agent connection's the
// fewest of all its workspaces', a key for one workspace that one's — rather
// than "a year" the server then cuts short (2026-12-02). Only members read
// the policy itself; this is what it does to their own keys.
func heldKeyDaysOf(app core.App, personID string) ([]mcpConnectionListKeyDays, error) {
	workspaceIDs, err := userKeyPersonWorkspaces(app, personID)
	if err != nil {
		return nil, err
	}
	workspaceIDs = uniqueNonemptyStrings(workspaceIDs)
	policies, err := workspaceKeyPolicies(app, workspaceIDs)
	if err != nil {
		return nil, err
	}
	held := []mcpConnectionListKeyDays{}
	for _, workspaceID := range workspaceIDs {
		if days := policies[workspaceID].MaxDays; days > 0 {
			held = append(held, mcpConnectionListKeyDays{WorkspaceID: workspaceID, Days: days})
		}
	}
	return held, nil
}
