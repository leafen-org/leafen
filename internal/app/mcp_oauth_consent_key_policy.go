package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An OAuth connection being allowed meets its person's organizations' key
// policy (organization_key_policy_reach.go) as a key made by code does:
// where none of the workspaces it would reach takes keys, an agent's consent
// says so before its person allows it (mcpConsentStanding), and allowing is
// refused with the policy's reason, which the screen says in its person's
// words — a connection an agent's program makes reaching all its person's
// workspaces, an app's those chosen. One whose organization doesn't take
// keys among others is held out of that one at each call.

// admitMCPOAuthGrant checks a grant being allowed: its client approved for
// the workspaces chosen (assertMCPClientApprovedForWorkspaces), and taken by
// the key policy of one organization at least of those it reaches.
func admitMCPOAuthGrant(app core.App, workspaces []mcpGovernanceWorkspace, ownerID, resource string,
	governance mcpGovernanceContext) error {
	// An agent's program granted for a person in no workspace reaches no
	// organization's, to approve it there (agentReachesWithoutWorkspace).
	if len(workspaces) > 0 || !oauthAgentReachesServices(app, ownerID, governance.ClientID, resource) {
		if err := assertMCPClientApprovedForWorkspaces(app, workspaces, governance); err != nil {
			return err
		}
	}
	reached := make([]string, 0, len(workspaces))
	for _, workspace := range workspaces {
		reached = append(reached, workspace.ID)
	}
	if oauthAgentConnection(governance.ClientID, resource) {
		var err error
		if reached, err = userKeyPersonWorkspaces(app, ownerID); err != nil {
			return err
		}
	}
	refusal, err := oauthGrantRefusal(app, reached, time.Now().UnixMilli())
	if err == nil && refusal != "" {
		err = userKeyPolicyError{refusal}
	}
	return err
}

// mcpOAuthGrantRefused says whether allowing met a refusal its person is told of.
func mcpOAuthGrantRefused(err error) bool {
	var policy userKeyPolicyError
	return errors.Is(err, errMCPClientNotApproved) || errors.As(err, &policy)
}

// mcpOAuthGrantRefusal answers allowing refused: by the key policy, its
// reason and its cause; else by the workspaces' administrators, who haven't
// approved the agent.
func mcpOAuthGrantRefusal(event *core.RequestEvent, err error) error {
	if policy := (userKeyPolicyError{}); errors.As(err, &policy) {
		cause, said := mcpDeviceRefusalOf(policy)
		apiErrorBecause(event, "", cause)
		return apiError(event, http.StatusForbidden, errorCodeUserKeyPolicy, said)
	}
	return mcpGovernanceManagementError(event, errMCPClientNotApproved, "oauth-consent-approval")
}
