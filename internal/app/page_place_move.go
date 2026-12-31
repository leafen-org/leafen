package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page moves between teamspaces, and between private pages and a
// teamspace: under a page elsewhere, or to the top of a
// teamspace or of the mover's private pages. Only someone with full access
// to the page moves it to another place, and only where they may add pages:
// under a page they can edit, at the top of a teamspace they can edit in, or
// at the top of their own private pages. The pages under it go with it, its
// databases' pages and the pages under those included, but for one whose
// access is its own, which keeps it (page_place_move_closed.go). A page moved to the
// top of private pages is shared with no one; a page moved under a private
// page, like the pages under a moved page, keeps its own shares. A restricted
// member kept from making private pages moves none to the top of them, and a
// guest only, while waiting to be a member, their own private pages.

// pagePlace is where a page lives: a teamspace, or one person's private
// pages.
type pagePlace struct {
	TeamspaceID    string
	PrivateOwnerID string
}

func pagePlaceOf(page *core.Record) pagePlace {
	return pagePlace{TeamspaceID: page.GetString("teamspace_id"), PrivateOwnerID: page.GetString(privatePageOwnerField)}
}

// authorizePagePlaceMove reports whether the mover may take the page to its
// new place: by its full access, to where they may put it (mayPutPageThere).
func authorizePagePlaceMove(
	app core.App, actorID string, authorization pageAuthorization, parentID string, destination pagePlace,
) (bool, error) {
	if moves, err := mayMoveFromPage(app, actorID, authorization.Page.Id); err != nil || !moves {
		return false, err
	}
	return mayPutPageThere(app, actorID, authorization, parentID, destination)
}

// mayPutPageThere reports whether the mover may put the page where it goes:
// under a page they can edit, at the top of a teamspace they can edit in —
// the one it is in too — or at the top of their private pages. A database's
// page leaving its database for the top of a place is asked the same
// (checkDatabaseRowToPagePlace).
func mayPutPageThere(
	app core.App, actorID string, authorization pageAuthorization, parentID string, destination pagePlace,
) (bool, error) {
	workspaceID := authorization.Workspace.WorkspaceID
	switch {
	case parentID != "":
		parent, err := authorizePageBody(app, actorID, parentID, permissionWorkspaceWrite)
		if isPermissionDenied(err) {
			return false, nil
		}
		return err == nil && parent.Workspace.WorkspaceID == workspaceID, err
	case destination.TeamspaceID != "":
		workspace, role, err := effectiveTeamspacePageAccessRole(app, actorID, workspaceID, destination.TeamspaceID)
		if isPermissionDenied(err) {
			return false, nil
		}
		return err == nil && role >= pageAccessRoleEdit && workspace.WorkspaceID == workspaceID, err
	default:
		closed, err := privateTopClosed(app, actorID, workspaceID)
		if isPermissionDenied(err) {
			return guestKeepsOwnPrivatePage(app, actorID, authorization)
		}
		return err == nil && !closed, err
	}
}

// authorizeDatabaseRowPlaceMove admits a database page leaving its database
// — under a page, to the top of a place, or into another database, on its
// page or another — only for someone with full access to it, as every move
// of a page asks: it takes on the new parent's sharing, as any moved page does
// — and holding no value they may not edit (database_row_move_uneditable.go).
func authorizeDatabaseRowPlaceMove(
	app core.App, actorID string, authority databaseRowPageAuthority, _ *core.Record,
) error {
	record, err := findRecordRemembered(app, pagesCollection, authority.RowID)
	if err != nil {
		return err
	}
	if _, err = authorizeRowPageRecord(app, actorID, record, pageAccessRoleFullAccess); isPermissionDenied(err) {
		return errDatabaseRowPageMoveDenied
	} else if err != nil {
		return err
	}
	return refuseUneditableValuesMoved(app, actorID, authority.RowID)
}

// movePageTreeToPlace puts the page and every page under it in the place,
// but for the pages whose access is their own — their sharing set apart, or
// their place not the one the page had before the move (from) — which keep
// it with the pages under them when a person (actorID; "" for a move made by
// no person, which reads no from) moves the page (page_place_move_closed.go).
func movePageTreeToPlace(app core.App, actorID, ownerID, workspaceID, pageID string, from, place pagePlace) error {
	kept, err := pagesWithOwnAccess(app, actorID, ownerID, workspaceID, pageID, from)
	if err != nil {
		return err
	}
	if actorID != "" {
		if err := refuseOpeningAgain(app, ownerID, workspaceID, pageID, kept, from, place); err != nil {
			return err
		}
	}
	params, err := pageTreeParams(ownerID, workspaceID, []string{pageID}, kept)
	if err != nil {
		return err
	}
	params["teamspaceId"], params["privateOwnerId"] = place.TeamspaceID, place.PrivateOwnerID
	// CROSS JOIN steps from the tree by key (parent, page): SQLite's own order
	// read the workspace's every page and the owner's every source for each
	// page of the tree.
	_, err = app.DB().NewQuery(pageTreeSQL + `
		UPDATE {{leafen_pages}} SET [[teamspace_id]] = {:teamspaceId}, [[private_owner_id]] = {:privateOwnerId}
		WHERE [[workspace]] = {:workspaceId} AND [[id]] IN (SELECT [[id]] FROM [[tree]])
			AND ([[teamspace_id]] != {:teamspaceId} OR [[private_owner_id]] != {:privateOwnerId})
	`).Bind(params).Execute()
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(pageTreeSQL + pageTeamspaceRolesLeftSQL("[[tree]]")).Bind(params).Execute()
	return err
}

// pageTeamspaceRolesLeftSQL drops the roles a teamspace's people had on the
// pages of tree, a WITH table before it, that are no longer in that
// teamspace, each found by its page: a move of a page reads the roles of
// the pages it moved, where reading them by the workspace read every page's
// roles there for each move.
func pageTeamspaceRolesLeftSQL(tree string) string {
	return `
		DELETE FROM {{leafen_page_teamspace_roles}}
		WHERE [[page_id]] IN (SELECT [[id]] FROM ` + tree + `) AND [[teamspace_id]] != (
			SELECT [[page]].[[teamspace_id]] FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = {{leafen_page_teamspace_roles}}.[[page_id]])`
}

// unsharePrivatePage removes everyone's shares of a page moved to the top of
// private pages, and its unlink from a parent it no longer has; a share
// dialog open on it reads the page again.
func unsharePrivatePage(app core.App, workspaceID, pageID, actorID string, now time.Time) error {
	if err := auditPageMadePrivate(app, workspaceID, pageID, actorID, now); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_share_unlinks}} WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pageId": pageID}).Execute(); err != nil {
		return err
	}
	result, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_page_permissions}} WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pageId": pageID}).Execute()
	if err != nil {
		return err
	}
	if removed, err := result.RowsAffected(); err != nil || removed == 0 {
		return err
	}
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_public_mutation_states}} SET [[revision]] = [[revision]] + 1, [[updated_by]] = {:actorId},
			[[updated_at]] = {:updatedAt}
		WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "pageId": pageID, "actorId": actorID,
		"updatedAt": now.UnixMilli(),
	}).Execute()
	return err
}
