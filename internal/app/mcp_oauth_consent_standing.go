package app

import (
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What the consent screen says of its person before they choose
// (readMCPOAuthConsent): how many connections they may still make — an app
// acting as itself counts under its own account, so none for it — and, for
// an agent's program, why no agent connection of theirs can be made where it
// would reach none of their workspaces (agentConnectNothingToReach): they are
// only a guest here, in organizations that turned guests' agents off, or have
// no workspace yet — or the organizations of all of them turned keys off.
// The screen says that in place of an "연결 허용" lying pressed down with no
// reason.
const (
	mcpConsentAgentRefusalGuest       = "guest"
	mcpConsentAgentRefusalNoWorkspace = "noWorkspace"
	mcpConsentAgentRefusalKeysOff     = mcpDeviceRefusedOrganizationKeysOff
)

func mcpConsentStanding(app core.App, personID, clientID, resource string, integration bool, response *mcpOAuthConsentResponse) error {
	if integration {
		return nil
	}
	var err error
	if response.ActiveConnections, err = countActiveMCPConnections(app, personID, time.Now().UnixMilli()); err != nil {
		return err
	}
	response.ConnectionLimit = maxActiveMCPConnectionsPerOwner
	if !oauthAgentConnection(clientID, resource) {
		return nil
	}
	reached, err := userKeyPersonWorkspaces(app, personID)
	if err != nil {
		return err
	}
	if len(reached) > 0 {
		// None of their workspaces' organizations takes keys (mcp_oauth_consent_key_policy.go).
		if refusal, err := oauthGrantRefusal(app, reached, time.Now().UnixMilli()); err != nil || refusal == "" {
			return err
		}
		response.AgentRefusal = mcpConsentAgentRefusalKeysOff
		return nil
	}
	switch refusal := agentConnectNothingToReach(app, personID); {
	case errors.Is(refusal, errAgentConnectGuest):
		response.AgentRefusal = mcpConsentAgentRefusalGuest
	case errors.Is(refusal, errAgentConnectNoWorkspace):
		response.AgentRefusal = mcpConsentAgentRefusalNoWorkspace
	default:
		return refusal
	}
	return nil
}
