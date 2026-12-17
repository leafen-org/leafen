package app

import (
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An invitation's answer gives the link to hand its person, beside its key,
// as the screen's copy buttons make it: a workspace's invitation opens
// "/#invitation=<key>", a page shared with an email "/pages/<page>#invitation=<key>",
// at the address links others open are made at. A server that sends no mail
// leaves the link the only way in: an agent's email invitation answered
// "invited", "inviteEmail": false and nothing to hand on, and the list gave
// the key alone (2026-12-03: two administrators copied five links from the
// screen, one invited nine people by name instead). An invitation by name
// answers so too (workspace_name_invitations.go).

// invitationLink is the link an invitation's key opens at path ("/" or
// "/pages/<page>"), or "" when the server's address can't be told.
func invitationLink(request *http.Request, path, token string) string {
	if token == "" || request == nil {
		return ""
	}
	origin, err := publicServerOrigin(request)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(origin, "/") + path + "#invitation=" + url.QueryEscape(token)
}

// withWorkspaceInvitationLinks gives each waiting invitation of a
// workspace that holds its key the link to hand on.
func withWorkspaceInvitationLinks(event *core.RequestEvent, invitations []workspaceMemberInvitation) {
	for index := range invitations {
		invitations[index].URL = invitationLink(event.Request, "/", invitations[index].SignupToken)
	}
}

// workspaceEmailInvitationLink is the link of the waiting invitation of an
// email to a workspace and the key it holds, read after it was made, or "".
func workspaceEmailInvitationLink(event *core.RequestEvent, workspaceID, email string) (link, token string) {
	invitation, found, err := waitingWorkspaceMemberInvitation(event.App, workspaceID, email)
	if err != nil || !found {
		return "", ""
	}
	return invitationLink(event.Request, "/", invitation.SignupToken), invitation.SignupToken
}

// withShareInvitationLinks gives each share of a page with an email that
// holds its key the link to hand on; what a reader may not see has no key.
func withShareInvitationLinks(event *core.RequestEvent, state publicMutationState) publicMutationState {
	for index := range state.Permissions {
		state.Permissions[index].InvitationURL = invitationLink(event.Request,
			pagesPagePath(url.PathEscape(state.PageID)), state.Permissions[index].SignupToken)
	}
	return state
}

// withShareResponseInvitationLinks is a sharing change's answer with the
// links of its shares with an email.
func withShareResponseInvitationLinks(event *core.RequestEvent, response publicMutationResponse) publicMutationResponse {
	response.State = withShareInvitationLinks(event, response.State)
	return response
}

// The operations list says where the link is, beside the operations that
// make and list invitations.
func init() {
	for shape, note := range map[string]string{
		"POST /workspaces/{workspaceId}/members": "An email's invitation answers with url, the link to hand the person: " +
			"the only way in when inviteEmail is false, as the server sent no mail. " +
			"A link passed on so makes the email theirs inside this workspace only; the mailed one, on the whole server. " +
			"Past the server's limit on invitation mail the mail goes later: mailWaitsUntil is when, in milliseconds since 1970. " +
			"GET /workspaces/{workspaceId}/invitations lists each waiting invitation's url and mail too.",
		"GET /workspaces/{workspaceId}/members": "For a workspace's owner the first page carries the first invitations waiting, " +
			"oldest first, and invitationCount, how many wait in all; where there are more, " +
			"GET /workspaces/{workspaceId}/invitations goes on from invitationsNext.",
		"GET /workspaces/{workspaceId}/invitations": "Oldest first, a window at a time: cursor is the nextCursor of the window before, and limit how many. " +
			"Each has its url, the link to hand the person; mailWaitsUntil where its mail goes later, past the limit: " +
			"when, in milliseconds since 1970; and mailFailed where it couldn't be sent.",
	} {
		shape = nativeOperationShape(shape)
		if held := nativeOperationNotes[shape]; held != "" {
			note = held + " " + note
		}
		nativeOperationNotes[shape] = note
	}
}
