package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who reads a page's past — a version as it was, a version's changes, the
// versions bookmarked on it, an inline database as it was, and the agents'
// version tools, which read the same — is one who may comment on the page or
// edit it. Notion's page "⋯" gives its version history to one who may edit
// it (its owner, a member, a guest allowed to edit), and its Android app
// gives the page's updates, which strike what a change deleted, to one who
// may comment on it too; one who may only read the page has neither, a guest
// or a member alike (opensPageUpdates in the web app). So text written by
// mistake and deleted again stays out of reach of a page's readers. The list
// of the page's versions — who changed it and when, no content — reads as
// the page does, as its activity card reads its last edit's connection.
// Every route and tool that reads a page's past asks this one rule.

// errPageHistoryReadOnly refuses a page's past to one who may only read the page.
var errPageHistoryReadOnly = errors.New("page history needs comment access")

// pageHistoryReadOnlyMessage says why, in the API's and the agents' answers alike.
const pageHistoryReadOnlyMessage = "This page's earlier versions open to people who may comment on it or edit it; you may only view it."

// authorizePageHistoryContents authorizes reading the past of a page — a
// database's row page's too, whose role comes from the page above it or its
// own shares — to one whose role on it is comment, edit or full access.
func authorizePageHistoryContents(app core.App, principalID, pageID string) (pageAuthorization, error) {
	authorization, err := authorizePage(app, principalID, pageID, permissionWorkspaceRead)
	if err != nil {
		return pageAuthorization{}, err
	}
	if authorization.AccessRole < pageAccessRoleComment {
		return pageAuthorization{}, errPageHistoryReadOnly
	}
	return authorization, nil
}

// writePageHistoryReadOnly answers a reader asking for a page's past.
func writePageHistoryReadOnly(event *core.RequestEvent) error {
	return apiError(event, http.StatusForbidden, errorCodePermissionDenied, pageHistoryReadOnlyMessage)
}

// mcpHistoryReadable refuses a version tool the past of a page its account
// may only read, in the same words.
func mcpHistoryReadable(app core.App, authority mcpAuthority, pageID string) error {
	_, err := authorizePageHistoryContents(app, authority.PrincipalID, pageID)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errPageHistoryReadOnly):
		return mcpDenied("%s", pageHistoryReadOnlyMessage)
	case isPermissionDenied(err):
		return errMCPScopeDenied
	default:
		return failedBecause(errMCPToolFailed, err)
	}
}
