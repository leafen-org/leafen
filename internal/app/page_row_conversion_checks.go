package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The checks that admit a database page turned into a page under its new
// parent or at the top of a place, and a page turned into a database page
// (page_row_conversion.go).

// checkDatabaseRowToPageParent admits the page the database page moves
// under: one the mover may add pages to, in the same workspace, in another
// place only for someone with full access to the database page, outside the
// trash, not inside the database page, not a full-page database and, in the
// app, not locked for the mover (pageLockedFor; Notion's API moves one under
// a locked page), each refused for its reason
// (page_row_conversion_refusals.go).
func checkDatabaseRowToPageParent(app core.App, request databaseRowToPageRequest, authority databaseRowPageAuthority) error {
	if request.ParentID == "" {
		return checkDatabaseRowToPagePlace(app, request, authority)
	}
	parent, err := authorizePageBody(app, request.PrincipalID, request.ParentID, permissionWorkspaceWrite)
	if isPermissionDenied(err) {
		if unseen := destinationPageUnseen(app, request.PrincipalID, request.ParentID, "targetPageId"); unseen != nil {
			return unseen
		}
		return destinationViewOnlyOr(app, request.PrincipalID, request.ParentID, "targetPageId", "the page "+request.ParentID,
			rowUnderPageAccessRefused(request.ParentID))
	}
	if err != nil {
		return err
	}
	if parent.Workspace.WorkspaceID != authority.WorkspaceID {
		return rowUnderPageCrossing(app, authority, request.ParentID, parent.Workspace.WorkspaceID)
	}
	if err := authorizeDatabaseRowPlaceMove(app, request.PrincipalID, authority, parent.Page); errors.Is(err, errDatabaseRowPageMoveDenied) {
		return rowToPlaceAccessRefused("targetPageId")
	} else if err != nil {
		return err
	}
	if inTrash, err := pageInTrashPath(app, request.ParentID); err != nil || inTrash {
		return errors.Join(err, rowUnderTrashedPageRefused(request.ParentID, inTrash))
	}
	if within, err := pageAncestryIncludes(app, request.ParentID, authority.RowID); err != nil || within {
		return errors.Join(err, rowUnderPageInsideRefused(request.ParentID, within))
	}
	if fenced, err := wikiMutationFenceActive(app, request.ParentID); err != nil || fenced {
		return errors.Join(err, rowUnderWikiBusyRefused(request.ParentID, fenced))
	}
	locked := false
	if request.Lock == pageLockEnforced {
		if locked, err = pageLockedFor(app, parent.Page, request.PrincipalID); err != nil {
			return err
		}
	}
	if locked || isFullPageDatabase(parent.Page) {
		return rowUnderPageRefused(request.ParentID, locked)
	}
	return nil
}

// checkDatabaseRowToPagePlace admits the place at whose top the database
// page goes, as a page's move to the top of a place is (authorizePagePlaceMove):
// only where the mover may put pages (mayPutPageThere) — a teamspace they edit
// in, the one it is in too, or their private pages — and only for someone
// with full access to it, as every move of a page asks. None named is the
// place it is in. A page of a data source in the trash taken out of it to
// the person's private pages is that page's restore
// (database_source_trash_rows.go), asked nothing more here.
func checkDatabaseRowToPagePlace(app core.App, request databaseRowToPageRequest, authority databaseRowPageAuthority) error {
	if request.FromTrashedSource {
		return nil
	}
	record, err := app.FindRecordById(pagesCollection, authority.RowID)
	if err != nil {
		return err
	}
	field, place := "targetTopLevel", pagePlaceOf(record)
	if request.Place != nil {
		field, place = "targetTeamspaceId", *request.Place
	}
	page := pageAuthorization{Workspace: workspaceAuthorization{WorkspaceID: authority.WorkspaceID}, Page: record}
	if puts, err := mayPutPageThere(app, request.PrincipalID, page, "", place); err != nil {
		return err
	} else if !puts {
		return rowToTopAccessRefused(place.TeamspaceID != "")
	}
	if err := authorizeDatabaseRowPlaceMove(app, request.PrincipalID, authority, nil); errors.Is(err, errDatabaseRowPageMoveDenied) {
		return rowToPlaceAccessRefused(field)
	} else if err != nil {
		return err
	}
	return nil
}

// checkPageToDatabaseRow admits a page into a database: a live page of the
// database's workspace, out of the page it is in only for one who may edit
// that page, as every move of a page out of it (pageLeavingAboveRefusal) — so
// a page shared with someone under another's private page doesn't leave it
// for a database of theirs by any road, the app's, the API's, MCP's or a
// sidebar drop; only for someone with full access to it, in its own place
// too, as every move of a page asks (mayMovePageIntoDatabase) — a member
// given only edit moves it into no database, their "옮기기" dimmed — each
// but an import's own page (authorizePageToBeRow) — into a
// database that takes added rows (database_added_rows.go) outside the Trash
// and outside the page, holding no published site, and, in
// the app, not under a page locked for the mover, which keeps it (no
// "옮기기" until its parent is unlocked for the reader; the API moves it all
// the same) — each refused for its
// reason (page_row_conversion_refusals.go). No lock on the database refuses
// it (database_move_lock.go).
func checkPageToDatabaseRow(
	app core.App, request pageToDatabaseRowRequest, page, container pageAuthorization,
) error {
	record := page.Page
	if page.Workspace.WorkspaceID != container.Workspace.WorkspaceID {
		return pageIntoDatabaseRefusal(app, request, page.Workspace.WorkspaceID, container.Workspace.WorkspaceID)
	}
	if refusal := pageIntoDatabaseStateRefused(record); refusal != nil {
		return refusal
	}
	if refusal, err := pageLeavingAboveRefusal(app, request.PrincipalID, record, !request.Imported); err != nil {
		return err
	} else if refusal != nil {
		return pageIntoDatabaseAboveRefused(record, refusal)
	}
	if !request.Imported {
		if moves, err := mayMovePageIntoDatabase(app, request, record); err != nil {
			return err
		} else if !moves {
			return pageIntoDatabaseAccessRefused()
		}
	}
	if err := pageIntoDatabaseSourceRefused(app, request.DataSourceID, request.ContainerPageID); err != nil {
		return err
	}
	if within, err := pageAncestryIncludes(app, request.ContainerPageID, record.Id); err != nil || within {
		return errors.Join(err, pageIntoOwnDatabaseRefused(within))
	}
	var published int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_public_share_links}} WHERE [[root_page_id]] = {:id} AND [[enabled]] = 1
	`).Bind(dbx.Params{"id": record.Id}).Row(&published); err != nil {
		return err
	}
	if published > 0 {
		return errPageRowConversionShared
	}
	if request.Lock != pageLockEnforced {
		return nil
	}
	locked, err := pageMoveLockConflict(app, request.PrincipalID, page, nil)
	if err != nil {
		return err
	}
	if locked {
		return pageIntoDatabaseLockedRefused(record)
	}
	return nil
}

// mayMovePageIntoDatabase reports whether the mover may take the page into a
// database: by its full access, as every move of a page (mayMoveFromPage);
// or, a page a block move made where its block stood (MadeFromBlock), going
// in as that block, whose leaving was asked as the blocks' — one the mover
// made and that has no sharing of its own, so the move takes from it nothing
// but what the page above gave it. Another page named so is asked as any.
func mayMovePageIntoDatabase(app core.App, request pageToDatabaseRowRequest, page *core.Record) (bool, error) {
	if request.MadeFromBlock && page.GetString("created_by") == request.PrincipalID {
		var shared bool
		err := app.DB().NewQuery(`
			SELECT EXISTS(SELECT 1 FROM {{leafen_page_permissions}} WHERE [[page_id]] = {:page})
				OR EXISTS(SELECT 1 FROM {{leafen_page_share_unlinks}} WHERE [[page_id]] = {:page})
		`).Bind(dbx.Params{"page": page.Id}).Row(&shared)
		if err != nil || !shared {
			return err == nil, err
		}
	}
	return mayMoveFromPage(app, request.PrincipalID, page.Id)
}

// authorizePageToBeRow is the page a move into a database takes: one the
// mover may change; or the page an import of theirs made to be the
// database's row (Imported), judged by the database alone — so one who may
// add rows to it but no page of the workspace, a guest, brings a file in as a
// row (workspace_import_database_place.go). It must still be theirs, of the
// database's workspace, and no row yet.
func authorizePageToBeRow(app core.App, request pageToDatabaseRowRequest, container pageAuthorization) (pageAuthorization, error) {
	if !request.Imported {
		return authorizePage(app, request.PrincipalID, request.PageID, permissionWorkspaceWrite)
	}
	record, err := app.FindRecordById(pagesCollection, request.PageID)
	if err != nil {
		return pageAuthorization{}, refusedUnlessStorage(permissionDenied(), err)
	}
	if record.GetString("workspace") != container.Workspace.WorkspaceID || record.GetString("created_by") != request.PrincipalID ||
		record.GetString("data_source_id") != "" {
		return pageAuthorization{}, permissionDenied()
	}
	return pageAuthorization{Workspace: container.Workspace, Page: record}, nil
}
