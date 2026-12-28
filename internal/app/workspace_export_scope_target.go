package app

import (
	"database/sql"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export's scope names its page, database or block by any ID the MCP
// tools and the Notion-compatible API give for it, as a route's path takes
// one (native_api_id_aliases.go): an agent exporting a database as CSV gave
// the collection://… notion-fetch wrote and the database's own ID, and was
// told each time that the workspace wasn't found. A scope naming nothing the
// person can open there is answered as not found by its own kind and the ID
// sent, with what scope.targetId takes for that kind; one they can open but
// may not export keeps the workspace's answer.

// workspaceExportScopeTargetID is the ID an export's scope acts on for the
// one given: a page's own (a full-page database's for the database's own
// ID), a data source's own (notion-fetch's collection://…, or the database's
// when it shows one data source), a block's with its dashes. A linked
// database's stays its own, or the export would forget it was asked for by
// that one: its name and the view it shows (resolveWorkspaceExportLinkedView).
func workspaceExportScopeTargetID(app core.App, scope workspaceExportScope) string {
	switch scope.Kind {
	case workspaceExportScopePage:
		return nativeDatabasePage(app, nativeIDWithDashes(scope.TargetID), false)
	case workspaceExportScopeDatabase:
		id := nativeIDWithDashes(scope.TargetID)
		// dropped read: unread, it goes on as the source it shows
		if linked, err := linkedDatabaseNamed(app, id); err == nil && linked.SourceID != "" {
			return id
		}
		return nativeDataSourceID(app, scope.TargetID)
	case workspaceExportScopeBlockSubtree:
		return nativeIDWithDashes(scope.TargetID)
	}
	return scope.TargetID
}

// workspaceExportScopeTargetKinds are the kinds a refusal names a scope's
// target by, with what scope.targetId takes for it.
var workspaceExportScopeTargetKinds = map[string]struct{ kind, takes string }{
	workspaceExportScopePage: {"page", "a page's ID, as notion-fetch or a page's address gives it (a full-page database's too)"},
	workspaceExportScopeDatabase: {"data source", "a database's data source: the collection://… notion-fetch gives, " +
		"or the database's own ID when it shows one data source"},
	workspaceExportScopeBlockSubtree: {"block", "a block's ID on a page"},
}

// answerWorkspaceExportTargetMissing answers an export refused for its scope
// with the scope's target not found, when the person can't open it in the
// workspace (true, with the answer written); false when they can, or the
// scope is the workspace's.
func answerWorkspaceExportTargetMissing(
	event *core.RequestEvent, actorID, workspaceID string, scope workspaceExportScope, sentTargetID string,
) (bool, error) {
	named, scoped := workspaceExportScopeTargetKinds[scope.Kind]
	if !scoped {
		return false, nil
	}
	open, err := workspaceExportScopeTargetOpen(event.App, actorID, workspaceID, scope)
	if err != nil {
		return true, apiErrorFrom(event, http.StatusInternalServerError, errorCodeWorkspaceExportCreateFailed, "Couldn't start the export.", err)
	}
	if open {
		return false, nil
	}
	apiErrorAbout(event, &apiErrorTarget{Kind: named.kind, ID: sentTargetID})
	return true, apiError(event, http.StatusNotFound, errorCodeWorkspaceExportTargetNotFound,
		"Export target not found: scope.targetId names no "+named.kind+" you can open in this workspace. "+
			"For kind "+scope.Kind+" it is "+named.takes+".")
}

// workspaceExportScopeTargetOpen says whether the person can open the
// scope's target in the workspace: its page, or a database shared with them
// on its own.
func workspaceExportScopeTargetOpen(app core.App, actorID, workspaceID string, scope workspaceExportScope) (bool, error) {
	pageID := scope.TargetID
	table := ""
	switch scope.Kind {
	case workspaceExportScopeDatabase:
		scope.TargetID = nativeDataSourceID(app, scope.TargetID)
		table = "leafen_data_sources"
	case workspaceExportScopeBlockSubtree:
		table = "leafen_blocks"
	}
	if table != "" {
		err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{` + table + `}} WHERE [[id]] = {:targetId} AND [[workspace_id]] = {:workspaceId}`).
			Bind(dbx.Params{"targetId": scope.TargetID, "workspaceId": workspaceID}).Row(&pageID)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	page, err := authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView)
	if err == nil {
		return page.Workspace.WorkspaceID == workspaceID, nil
	}
	if !isPermissionDenied(err) || pageAccessHeld(err) != "" {
		return true, refusedUnlessStorage(nil, err)
	}
	if scope.Kind != workspaceExportScopeDatabase {
		return false, nil
	}
	database, err := dataSourceOwnDatabase(app, scope.TargetID)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	if database.ContainerID == "" || database.PageID != pageID {
		return false, nil
	}
	shared, err := authorizeInlineDatabase(app, actorID, pageID, database.ContainerID, pageAccessRoleView)
	if err != nil {
		return false, refusedUnlessStorage(nil, err)
	}
	return shared.Workspace.WorkspaceID == workspaceID, nil
}
