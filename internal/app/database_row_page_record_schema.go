package app

import (
	"cmp"
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every database row gets a page record of the same ID whose parent is its
// data source, as database pages are pages. In this step the page
// records follow the rows (the rows stay where they are authored), carry the
// title, icon, archive and provenance of their row pages, and stay out of
// what lists workspace pages: the sidebar's visibility, export counts and
// share graphs count only pages without a data source. Page authority does
// not yet open them; a row page opens by its row page authority.

// isDatabaseRowPageRecord reports a page record that is a database row's.
func isDatabaseRowPageRecord(page *core.Record) bool {
	return page != nil && page.GetString("data_source_id") != ""
}

// pageAncestryParentID names the page above a page: its parent page, for a
// page of a wiki the page it sits under in the wiki, or for another database
// page the page holding its database.
func pageAncestryParentID(app core.App, page *core.Record) (string, error) {
	if isDatabaseRowPageRecord(page) {
		return databaseRowPageAbove(app, page)
	}
	return strings.TrimSpace(page.GetString("parent_id")), nil
}

// databaseRowPageAbove reads the page above a database page: the page it
// sits under in its wiki, or the page holding its database.
func databaseRowPageAbove(app core.App, rowPage *core.Record) (string, error) {
	containerID, err := databaseRowPageContainer(app, rowPage)
	if err != nil {
		return "", err
	}
	wikiParentID, err := databaseRowWikiParent(app, rowPage)
	if err == nil && wikiParentID == "" {
		return containerID, nil
	}
	return wikiParentID, err
}

// databaseRowPageContainer reads the page holding the database a row page's
// data source belongs to.
func databaseRowPageContainer(app core.App, rowPage *core.Record) (string, error) {
	key := rowPageContainerMemoKey{
		sourceID: rowPage.GetString("data_source_id"), ownerID: rowPage.GetString("owner"),
		workspaceID: rowPage.GetString("workspace"),
	}
	// A database's items share it: read once a read scope (2026-10-17: a
	// search read it again for each item it found).
	return remembered(app, key, func() (string, error) {
		var containerID string
		err := app.DB().NewQuery(`
			SELECT [[page_id]] FROM {{leafen_data_sources}}
			WHERE [[id]] = {:sourceId} AND [[owner]] = {:ownerId} AND [[workspace_id]] = {:workspaceId}
				AND ` + databaseSourceNotTrashedSQL("{:sourceId}") + `
		`).Bind(dbx.Params{"sourceId": key.sourceID, "ownerId": key.ownerID, "workspaceId": key.workspaceID}).Row(&containerID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && containerID == "" {
			return "", permissionDenied()
		}
		if err != nil {
			return "", err
		}
		return databaseReadPage(app, key.sourceID, containerID)
	})
}

type rowPageContainerMemoKey struct{ sourceID, ownerID, workspaceID string }

// authorizeRowPageRecord authorizes a row page its state lets anyone have a
// role on — none while a deletion fences it, as one deleted for good is in
// its 30 days (page_deletion_hold.go): gone from its row's own routes
// (databaseRowPageAuthoritySQL), it is gone from every road by its page's id
// too, as pageStateAdmits refuses any other page a deletion fences — and so
// while a deletion fences a page above it. The page above, admitting it,
// answers that by its own decision; where its own shares or its own rule
// give it instead, its life does (rowPageGoneThroughOwnRole). Only the
// owner's lists of pages in their 30 days judge its role whatever its state
// (owner_listed_pages.go).
func authorizeRowPageRecord(
	app core.App, principalID string, rowPage *core.Record, minimum pageAccessRole,
) (pageAuthorization, error) {
	if rowPage.GetString("deletion_job_id") != "" {
		return pageAuthorization{}, permissionDenied()
	}
	authorization, byAbove, err := decideRowPageRole(app, principalID, rowPage, minimum)
	if err != nil {
		return authorization, err
	}
	if !byAbove {
		if gone, err := rowPageGoneThroughOwnRole(app, rowPage); err != nil || gone {
			return pageAuthorization{}, cmp.Or(err, permissionDenied())
		}
	}
	// A move that holds the page above holds a database's items with it,
	// whoever gives the role — that page, the item's own shares, or both, as a
	// share of the page reaches its items too: a value or a line added
	// meanwhile would be left behind (heldAbove).
	busy, err := heldAbove(app, rowPage)
	if err != nil {
		return pageAuthorization{}, err
	}
	return decisionUnderHold(app, busy, minimum, authorization, nil)
}

// authorizeRowPageRole authorizes a row page by the higher of the role the
// page above it gives — its database's page, or for a page of a wiki the page
// it sits under — and the role the row page is shared with; an unlinked one
// by its own (database_row_unlinked_access.go). The higher is its role
// whatever minimum was asked, which only refuses (decidePersonPageRole).
// The page above is judged as it stands by its own decision.
func authorizeRowPageRole(
	app core.App, principalID string, rowPage *core.Record, minimum pageAccessRole,
) (pageAuthorization, error) {
	authorization, _, err := decideRowPageRole(app, principalID, rowPage, minimum)
	return authorization, err
}

// decideRowPageRole is authorizeRowPageRole, telling too whether the page
// above admitted the row page (byAbove) rather than its own shares or its
// own rule.
func decideRowPageRole(
	app core.App, principalID string, rowPage *core.Record, minimum pageAccessRole,
) (pageAuthorization, bool, error) {
	if principalID == "" || minimum <= pageAccessRoleNone {
		return pageAuthorization{}, false, permissionDenied()
	}
	// One decision asks its questions once even in a write, as a page's
	// (authorizePageAccessRoleWithOwnedCopy): whether its sharing is unlinked
	// is asked by its own rule and again of its database's shares.
	app = withAccessMemo(app)
	if err := workspaceMoveFence(app, rowPage.GetString("workspace"), minimum); err != nil {
		return pageAuthorization{}, false, err
	}
	if decided, own, err := authorizeRowPageByOwnRule(app, principalID, rowPage, minimum); own {
		return decided, false, err
	}
	containerID, err := databaseRowPageAbove(app, rowPage)
	if isPermissionDenied(err) && minimum <= pageAccessRoleView {
		// The page of a data source in the trash, which has no place
		// above it while its source is there, reads as it opens from the
		// trash: through the page holding its database.
		if trashed, trashedErr := authorizeTrashedSourceRowPageRecord(app, principalID, rowPage); !isPermissionDenied(trashedErr) {
			return trashed, true, trashedErr
		}
	}
	if err != nil {
		return pageAuthorization{}, false, err
	}
	// The page above held a while gives its role as held (page_access_hold.go).
	decided, err := authorizePageAccessRole(app, principalID, containerID, pageAccessRoleView)
	containerHeld := cmp.Or(pageAccessHeld(err), decided.HeldBy)
	container, err := pageAccessDespiteHold(decided, err)
	if err != nil && !isPermissionDenied(err) {
		return pageAuthorization{}, false, err
	}
	containerRole := pageAccessRoleNone
	if err == nil {
		containerRole = container.AccessRole
	}
	// Its database's own shares give its rows what they give it, above the
	// page holding it (database_share_access.go).
	if containerRole < pageAccessRoleFullAccess {
		database, err := rowSharedDatabase(app, rowPage.Id, rowPage.GetString("data_source_id"), containerID)
		if err != nil {
			return pageAuthorization{}, false, err
		}
		if database.ContainerID != "" {
			shared, err := authorizeInlineDatabase(app, principalID, database.PageID, database.ContainerID, pageAccessRoleView)
			containerHeld = cmp.Or(containerHeld, pageAccessHeld(err), shared.HeldBy)
			shared, err = pageAccessDespiteHold(shared, err)
			if err != nil && !isPermissionDenied(err) {
				return pageAuthorization{}, false, err
			}
			if err == nil && shared.AccessRole > containerRole {
				if containerRole == pageAccessRoleNone {
					container.Workspace = shared.Workspace
				}
				containerRole = shared.AccessRole
			}
		}
	}
	grantRole := pageAccessRoleNone
	workspace := container.Workspace
	// The row's own shares count where the page above gives less than full
	// access: needed where it gives less than asked, else only to widen it.
	if containerRole < pageAccessRoleFullAccess {
		granted, grantWorkspace, grantErr := rowPageShareRole(app, principalID, rowPage)
		if grantErr != nil && (containerRole < minimum || !isPermissionDenied(grantErr) && !isGuestMFARequired(grantErr)) {
			return pageAuthorization{}, false, grantErr
		}
		if grantErr == nil {
			grantRole = granted
			if containerRole == pageAccessRoleNone {
				workspace = grantWorkspace
			}
		}
	}
	// A held way back holds the item only with its own database.
	if pageHoldLeavesReading(containerHeld) {
		if containerHeld, err = heldAbove(app, rowPage); err != nil {
			return pageAuthorization{}, false, err
		}
	}
	role := max(containerRole, grantRole)
	if role < minimum {
		return pageAuthorization{}, false, permissionDenied()
	}
	authorization := pageAuthorization{Workspace: workspace, Page: rowPage, AccessRole: role}
	if grantRole < minimum {
		decided, err := decisionUnderHold(app, containerHeld, minimum, authorization, nil)
		return decided, true, err
	}
	return authorization, containerRole >= minimum, nil
}

// rowPageGoneThroughOwnRole says a row page its own shares or its own rule
// admit is gone all the same: a deletion's fence — its 30 days, or a job
// taking it away — is on a page above it, however it is reached (page_life.go
// climbs through a wiki's places and the page holding a database). A share
// on a wiki, or on the page holding a database, reaches its pages after the
// page itself is deleted for good; they opened for the person shared it
// while everyone else found them gone (2026-12-02). As a page's own
// decision (pageStateAdmitsHeld), its life is read only where the workspace
// has a deletion under way.
func rowPageGoneThroughOwnRole(app core.App, rowPage *core.Record) (bool, error) {
	fences, err := workspacePageFences(app, rowPage.GetString("workspace"))
	if err != nil || !fences.Deleting {
		return false, err
	}
	life, err := readPageLife(app, rowPage.Id)
	return life.gone(), err
}

// rowPageShareRole is the role a row page's own shares, and a web link its
// reader came in by, give them, with the workspace as a page's shares
// admit them to it.
func rowPageShareRole(app core.App, principalID string, rowPage *core.Record) (pageAccessRole, workspaceAuthorization, error) {
	workspaceID := rowPage.GetString("workspace")
	// Once a read scope: a list's items share their workspace.
	record, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAccessRoleNone, workspaceAuthorization{}, permissionDenied()
	}
	if err != nil {
		return pageAccessRoleNone, workspaceAuthorization{}, err
	}
	if record.GetString("owner") != rowPage.GetString("owner") {
		return pageAccessRoleNone, workspaceAuthorization{}, permissionDenied()
	}
	grantWorkspace, err := authorizePageGrantWorkspace(app, principalID, record)
	if err != nil {
		return pageAccessRoleNone, workspaceAuthorization{}, err
	}
	role, err := effectiveUserPageAccessRole(app, workspaceID, rowPage.Id, principalID)
	return role, grantWorkspace, err
}
