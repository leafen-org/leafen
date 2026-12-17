package app

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// What a refused change of a workspace's members, guests and groups says to
// fix (request_refusal.go): the field as the request names it and what it
// takes, after "Check the member details.". Whether an address or an ID is
// someone's on this server is never said.

const (
	workspaceRestrictedUnavailableProblem = "restricted is left out or false: this server has no restricted members"
	workspaceMemberEmailProblem           = "email is one address, such as kim@example.com"
	workspaceGroupIconProblem             = "icon is an emoji, a built-in icon's name, a picture's https address or the ID of a picture uploaded to this workspace that you can use, or \"\" for none"
)

// workspaceMemberRoleProblem is why a member can't be added with a role, or
// "".
func workspaceMemberRoleProblem(role string) string {
	if role != workspaceRoleMember {
		return fmt.Sprintf("role is %s, not %.80q", workspaceRoleMember, role)
	}
	return ""
}

// workspaceMemberAddRefusal is why someone can't be added to a workspace as
// asked: their address, or what else the request says of them, so that a role
// it doesn't take isn't told as the address's fault.
func workspaceMemberAddRefusal(input workspaceMemberAddInput, emailValid bool) string {
	switch {
	case strings.TrimSpace(input.Email) == "" && strings.TrimSpace(input.UserID) == "":
		return refusalMessage("Check the member email.", "email is empty: give the address to invite, or userId, an account of this server")
	case !emailValid && strings.TrimSpace(input.UserID) == "":
		return refusalMessage("Check the member email.", workspaceMemberEmailProblem)
	}
	return refusalMessage("Check the member details.", firstNonempty(workspaceMemberRoleProblem(input.Role),
		textFieldProblem("message", input.Message, maxWorkspaceInvitationMessageRunes, false), queryPathProblem))
}

// workspaceGuestsProblem is why a list of guests can't be read as one.
func workspaceGuestsProblem(guests []string) string {
	return firstNonempty(workspaceImportListProblem("guests", len(guests), maxWorkspaceGuestRemovals),
		"guests lists each guest by the key GET /workspaces/{workspaceId}/guests gives them, none empty")
}

// workspaceGroupNameProblem is why a group's name isn't one, or "".
func workspaceGroupNameProblem(name string) string {
	if name == "" || utf8.RuneCountInString(name) > 200 {
		return "name is 1 to 200 characters"
	}
	return ""
}

// workspaceCreateProblem is why a workspace can't be made as asked.
func workspaceCreateProblem(input workspaceCreateInput) string {
	return firstNonempty(newIDBytesProblem("requestId", input.RequestID, maxWorkspaceCreationRequestIDLength),
		textFieldProblem("name", input.Name, maxWorkspaceCreationNameRunes, true))
}

// workspaceWelcomePageProblem is why a new workspace's first page can't be
// made as asked.
func workspaceWelcomePageProblem(input *workspaceWelcomePageInput) string {
	switch title := strings.TrimSpace(input.Title); {
	case title == "" || utf8.RuneCountInString(title) > maxWorkspaceWelcomeTitleRunes:
		return fmt.Sprintf("welcomePage.title is 1 to %d characters", maxWorkspaceWelcomeTitleRunes)
	case len(strings.TrimSpace(input.Markdown)) > maxWorkspaceWelcomeMarkdownBytes:
		return fmt.Sprintf("welcomePage.markdown is %d bytes, over %d", len(strings.TrimSpace(input.Markdown)), maxWorkspaceWelcomeMarkdownBytes)
	}
	return "welcomePage.markdown doesn't read as a page's Markdown"
}

// workspaceOwnerTransferProblem is why a workspace can't be handed over as
// asked.
func workspaceOwnerTransferProblem(input workspaceOwnerTransferInput) string {
	return firstNonempty(newIDBytesProblem("requestId", input.RequestID, maxWorkspaceOwnerTransferRequestIDLength),
		identifierFieldProblem("targetUserId", input.TargetUserID, maxWorkspacePermissionIdentifierLength, true), queryPathProblem)
}

// workspaceDeletionProblem is why a workspace can't be deleted as asked.
func workspaceDeletionProblem(input workspaceDeletionInput) string {
	if problem := newIDBytesProblem("requestId", input.RequestID, maxWorkspaceDeletionRequestIDLength); problem != "" {
		return problem
	}
	if input.ConfirmationName == "" {
		return "confirmationName is empty: the workspace's name, typed to confirm it"
	}
	return firstNonempty(textFieldProblem("confirmationName", input.ConfirmationName, maxWorkspaceStoredNameRunes, true), queryPathProblem)
}
