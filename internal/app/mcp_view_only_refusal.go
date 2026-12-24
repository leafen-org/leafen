package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent's tool that would change what the account it works as may only
// view or comment on says that, what the change takes and whom to ask, on
// each way to a database's settings — its data sources, views, templates,
// page layout and items — and to a page: told that the account "can't change
// it, or the page it is on", that there was no such page, or that the
// database's settings weren't found (2026-12-22), an agent took the database
// for gone where its person had only to ask for access. What the account
// can't open, or the connection wasn't given, keeps the tool's own refusal,
// which doesn't say whether it is there.

// mcpViewOnly is the refusal of a change to what the account may only view
// or comment on ("that page"; "it" for what the tool names).
func mcpViewOnly(what string) error {
	return mcpDenied("this account can view %s but not change it: that takes edit access to it, or to the page it is on — "+
		"ask someone who edits that page for it", what)
}

// mcpViewsOnly is whether the account may view or comment on a page the
// connection reaches, a database's template by its database's, but not edit it.
func mcpViewsOnly(app core.App, authority mcpAuthority, pageID string) bool {
	page, err := authorizePage(app, authority.PrincipalID, pageID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		page, err = authorizeDatabaseTemplateBody(app, authority.PrincipalID, pageID, pageAccessRoleView)
	}
	// dropped read: chooses the refusal's words only; unread, the tool's own refusal is told
	if err != nil || page.apartFromHold().AccessRole >= pageAccessRoleEdit || !mcpAuthorityReachesPageID(app, authority, pageID) {
		return false
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: page.Workspace.WorkspaceID},
		permissionWorkspaceRead)
	return err == nil && workspace.WorkspaceID == page.Workspace.WorkspaceID
}

// mcpCantChange is err, which refused the account a change to something on
// a page, as its tool says it.
func mcpCantChange(app core.App, authority mcpAuthority, pageID string, err error) error {
	refused := mcpRefusedUnlessStorage(errMCPCantChange, err)
	if errors.Is(refused, errMCPCantChange) && mcpViewsOnly(app, authority, pageID) {
		return mcpViewOnly("it")
	}
	return refused
}

// mcpCantAddItem is err, which refused the account a new item in a database,
// as its tool says it: a database it may only view isn't one it didn't find.
func mcpCantAddItem(app core.App, authority mcpAuthority, databasePageID string, err error) error {
	refused := mcpDatabasePageError(err)
	if errors.Is(refused, errMCPPageMissing) && mcpViewsOnly(app, authority, databasePageID) {
		return mcpViewOnly("that database")
	}
	return refused
}

// mcpNamedViewOnly is a refusal of a change to one of the targets a tool was
// given (mcpNamedRefusal), all of which the account opens, naming the first
// it may only view.
func mcpNamedViewOnly(app core.App, authority mcpAuthority, err error, named []mcpNamedTarget, pageIDs []string) error {
	if !errors.Is(err, errMCPCantChange) && !errors.Is(err, errMCPCantMovePage) {
		return err
	}
	for index, target := range named {
		if mcpViewsOnly(app, authority, pageIDs[index]) {
			return mcpViewOnly(fmt.Sprintf("the %s with ID %s", target.Kind, mcpReferenceID(target.Written)))
		}
	}
	return err
}
