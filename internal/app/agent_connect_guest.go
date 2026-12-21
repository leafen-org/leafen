package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's agent connects to what they reach: their workspaces and, as a
// guest, the pages shared with them (agent_guest_reach.go). One that would
// reach nothing can't be made, and every way to connect one says why in the
// same words, where before the consent screen's "연결 허용" lay pressed down
// with no reason: the OAuth consent screen (mcpConsentStanding), a
// connection code, a code typed in settings, `leafen connect`, a code
// another agent allows, and the answer an agent's request to connect gets
// (mcpDeviceAskAnswer).

// agentConnectNothingToReach is why a person whose agent would reach none of
// their workspaces can't connect one: they are only a guest here, in
// organizations that have turned guests' agents off, or have no workspace
// yet and no service beside the pages reaches them. nil for one whose agent
// reaches a service: the drive and the messenger each answer it as its
// person, with what that person may see there and nothing more, whether or
// not they are in any workspace (2026-12-20: a person who used the drive
// alone could connect no agent).
func agentConnectNothingToReach(app core.App, personID string) error {
	guest, err := loadBootstrapGuestWorkspaceWindow(app, personID, "", "", 1)
	if err != nil {
		return err
	}
	if len(guest) > 0 {
		return errAgentConnectGuest
	}
	if agentReachesServices() {
		return nil
	}
	return errAgentConnectNoWorkspace
}

// agentReachesServices says whether a service beside the pages that gives
// agents tools is on here: each answers an agent as the person it acts for.
func agentReachesServices() bool {
	for _, service := range switchedServices() {
		if ServiceOn(service.Name) && len(service.ToolGroups) > 0 {
			return true
		}
	}
	return false
}

// agentConnectRefusalWords are the words an API answer gives a refusal of
// agentConnectNothingToReach, to the person or their agent; false for any
// other error.
func agentConnectRefusalWords(err error) (string, bool) {
	switch {
	case errors.Is(err, errAgentConnectGuest):
		return "You're a guest here, and the organization that shared pages with you has turned guests' agents off, so an agent of yours can't connect. " +
			"An administrator there may turn them back on.", true
	case errors.Is(err, errAgentConnectNoWorkspace):
		return "You have no workspace for an agent to reach yet.", true
	}
	return "", false
}

// oauthAgentReachesServices says whether an agent's program granted
// Leafen's MCP may be allowed with no workspace chosen: its connection
// reaches all its person's workspaces, and with none, the services
// (agentConnectNothingToReach), which answer it as its person. An app
// registered with Leafen, or one granted the native API, still chooses one.
func oauthAgentReachesServices(app core.App, personID, clientID, resource string) bool {
	// dropped read: one that fails refuses, as a person reaching nothing is
	return oauthAgentConnection(clientID, resource) && agentConnectNothingToReach(app, personID) == nil
}

// agentReachesWithoutWorkspace says whether an agent connection, which
// reaches all its person's workspaces, works while they are in none: as the
// services beside the pages answer it as its person
// (agentConnectNothingToReach). An MCP token, kept to its one workspace,
// never does.
func agentReachesWithoutWorkspace(app core.App, reachesAll bool, ownerID string) bool {
	// dropped read: one that fails refuses the key this once, as a person reaching nothing is
	return reachesAll && agentConnectNothingToReach(app, ownerID) == nil
}

// authorizeAgentWorkspaces checks that the person still reaches each
// workspace a connection names (authorizeConnectionWorkspaces), none for an
// agent's that names none (agentReachesWithoutWorkspace).
func authorizeAgentWorkspaces(app core.App, ownerID string, workspaceIDs []string) error {
	return authorizeAgentWorkspacesWith(authorizeConnectionWorkspaces, app, ownerID, workspaceIDs)
}

// authorizeAgentWorkspacesWith checks them with authorize, which refuses
// none: each caller has refused none but an agent's already.
func authorizeAgentWorkspacesWith(authorize func(core.App, string, []string) error, app core.App, ownerID string, workspaceIDs []string) error {
	if len(workspaceIDs) == 0 {
		return nil
	}
	return authorize(app, ownerID, workspaceIDs)
}

// loadAgentGovernanceWorkspaces are the workspaces chosen, as their
// organizations govern them (loadMCPGovernanceWorkspaces); none where none
// was chosen, which only an agent's program of a person in no workspace is
// let do (oauthAgentReachesServices).
func loadAgentGovernanceWorkspaces(app core.App, workspaceIDs []string) ([]mcpGovernanceWorkspace, error) {
	if len(workspaceIDs) == 0 {
		return nil, nil
	}
	return loadMCPGovernanceWorkspaces(app, workspaceIDs)
}
