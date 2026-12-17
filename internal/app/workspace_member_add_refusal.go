package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceMemberAddRefusals are the reasons someone isn't added to a
// workspace or invited to it, each with its own code and what to do about it,
// so every screen and agent hears the same.
var workspaceMemberAddRefusals = []struct {
	err    error
	status int
	code   string
	say    string
}{
	{errWorkspaceMemberAddDisabled, http.StatusForbidden, errorCodeWorkspaceMemberAddDisabled,
		"Server policy blocked adding workspace members."},
	{errExternalWorkspacesDisabled, http.StatusForbidden, errorCodeExternalWorkspacesDisabled,
		"This person's organization doesn't let them join workspaces outside it."},
	// Someone the organization deactivated (its identity provider took them
	// out) isn't added back here; the administrator reactivates them first.
	{errOrganizationMemberInactive, http.StatusConflict, errorCodeWorkspaceMemberDeactivated,
		"This person is deactivated in the organization. Reactivate them first."},
	{errWorkspaceMemberInvitationsFull, http.StatusConflict, errorCodeWorkspaceMemberInvitationsFull,
		"This workspace has too many invitations waiting. Cancel some first."},
	{errWorkspaceMemberTargetMissing, http.StatusNotFound, errorCodeUserNotFound, "No account has this user ID."},
	{errWorkspaceMemberConflict, http.StatusConflict, errorCodeWorkspaceMemberConflict,
		"The workspace owner can't be changed to the member role."},
}

// answerWorkspaceMemberAddRefusal answers why someone wasn't added to a
// workspace or invited to it, wherever that was asked — adding by address or
// by account, an invitation by name, approving a member's request to add
// someone, joining by the invite link —: approving a request past the most
// invitations a workspace keeps waiting answered as a fault of the server's,
// with nothing to do. It says whether err was one.
func answerWorkspaceMemberAddRefusal(event *core.RequestEvent, err error) (bool, error) {
	for _, refusal := range workspaceMemberAddRefusals {
		if errors.Is(err, refusal.err) {
			return true, apiError(event, refusal.status, refusal.code, refusal.say)
		}
	}
	return false, nil
}

// workspaceMemberAddRefusalCode is the code of why someone wasn't added or
// invited, for work that adds many with no request to answer — a Notion
// move's people — and "" when err isn't one.
func workspaceMemberAddRefusalCode(err error) string {
	for _, refusal := range workspaceMemberAddRefusals {
		if errors.Is(err, refusal.err) {
			return refusal.code
		}
	}
	return ""
}
