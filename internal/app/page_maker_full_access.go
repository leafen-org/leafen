package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A private page moved to the top of a teamspace keeps the full access of
// the person whose private page it was as a share of the page's own, which
// the share window lists as its owner's row: when the teamspace's roles are
// lowered later, they keep their
// page. It is a share like any other, which the share window lists and
// changes. A page made at a teamspace's top gets no such share, its maker
// owner or member alike: they have it through the teamspace and everyone it
// lets in — an owner's and a member's new pages in a default and a closed
// teamspace alike, the member's at the teamspace's edit only.
// Pages moved before this keep their sharing as it was: nothing widens on
// an update. A sub-page and a database's row page follow their parent's
// sharing, so they get no such share of their own; one who moves a page
// keeps theirs (page_mover_full_access.go).

// sharePageInFull gives a person full access to the page as a share of its
// own: the person whose private page it was, now at the top of a teamspace,
// or one who moved it (keepMoverFullAccess). A share a database's rule gave
// them there becomes theirs, as a share granted over it does.
func sharePageInFull(app core.App, workspaceID, pageID, ownerID string, at int64) error {
	if ownerID == "" || ownerID == leafenSystemAuthorID {
		return nil
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_page_permissions}}
			([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],
			 [[created_by]],[[created_at]],[[updated_at]],[[invite_message]],[[notify_on_access]])
		VALUES ({:id},{:workspaceId},{:pageId},'user',{:ownerId},{:role},{:ownerId},{:at},{:at},'',0)
		ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
			[[role]]=excluded.[[role]],[[updated_at]]=excluded.[[updated_at]],[[rule_id]]=''
	`).Bind(dbx.Params{
		"id": securityRandomID(), "workspaceId": workspaceID, "pageId": pageID, "ownerId": ownerID,
		"role": teamspacePageRoleFullAccess, "at": at,
	}).Execute()
	if err != nil {
		return err
	}
	// A share window open on it reads the page again.
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_public_mutation_states}} SET [[revision]] = [[revision]] + 1, [[updated_by]] = {:ownerId}, [[updated_at]] = {:at}
		WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pageId": pageID, "ownerId": ownerID, "at": at}).Execute()
	return err
}

// settleMovedPage puts a moved page, and the pages under it, in its new place
// when that changed, settles its shares there and keeps its mover's full
// access (keepMoverFullAccess); it reads the page again.
func settleMovedPage(
	app core.App, authorization pageAuthorization, actorID string, from pagePlace, parentID string, to pagePlace, moverHeld bool, at int64,
) (*core.Record, error) {
	workspaceID, pageID := authorization.Workspace.WorkspaceID, authorization.Page.Id
	if from != to {
		if err := movePageTreeToPlace(app, actorID, authorization.Workspace.OwnerID, workspaceID, pageID, from, to); err != nil {
			return nil, err
		}
		if err := settleMovedPageShares(app, workspaceID, pageID, from, parentID, to, actorID, time.UnixMilli(at)); err != nil {
			return nil, err
		}
	}
	if err := keepMoverFullAccess(app, actorID, workspaceID, pageID, moverHeld, at); err != nil {
		return nil, err
	}
	return app.FindRecordById(pagesCollection, pageID)
}

// settleMovedPageShares settles a moved page's shares in its new place: at
// the top of private pages it is shared with no one (unsharePrivatePage);
// leaving private pages for the top of a teamspace, it keeps the full access
// of the person whose private page it was.
func settleMovedPageShares(
	app core.App, workspaceID, pageID string, from pagePlace, parentID string, to pagePlace, actorID string, at time.Time,
) error {
	switch {
	case parentID != "":
		return nil
	case to.TeamspaceID == "":
		return unsharePrivatePage(app, workspaceID, pageID, actorID, at)
	case from.TeamspaceID == "" && from.PrivateOwnerID != "":
		return sharePageInFull(app, workspaceID, pageID, from.PrivateOwnerID, at.UnixMilli())
	}
	return nil
}
