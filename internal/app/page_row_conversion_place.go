package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// placeDatabasePageLeft puts a database page that left its database, and the
// pages under it, in its new place: the person's private pages for one taken
// out of a data source in the trash, shared with no one, as its warning
// says its shares go; the place named at whose top it goes; or its new parent's place.
// The mover keeps its full access there (keepMoverFullAccess), which every
// such move but the trashed source's asked (checkDatabaseRowToPageParent).
// The pages under it are judged by from, its place in its database, as a
// moved page's are (movePageTreeToPlace).
func placeDatabasePageLeft(app core.App, request databaseRowToPageRequest, authority databaseRowPageAuthority, from pagePlace) error {
	switch {
	case request.FromTrashedSource:
		if err := movePageTreeToPlace(app, request.PrincipalID, authority.OwnerID, authority.WorkspaceID, authority.RowID,
			from, pagePlace{PrivateOwnerID: request.PrincipalID},
		); err != nil {
			return err
		}
		if err := unsharePrivatePage(app, authority.WorkspaceID, authority.RowID, request.PrincipalID, time.Now()); err != nil {
			return err
		}
	case request.ParentID == "" && request.Place != nil:
		if err := moveDatabaseRowPageToPlace(app, authority, request.PrincipalID, from, *request.Place); err != nil {
			return err
		}
	case request.ParentID != "":
		parent, err := app.FindRecordById(pagesCollection, request.ParentID)
		if err != nil {
			return err
		}
		if err := movePageTreeToPlace(app, request.PrincipalID, authority.OwnerID, authority.WorkspaceID, authority.RowID, from, pagePlaceOf(parent)); err != nil {
			return err
		}
	}
	if err := bringLineComments(app, request.ParentID, authority.RowID); err != nil {
		return err
	}
	return keepMoverFullAccess(app, request.PrincipalID, authority.WorkspaceID, authority.RowID, !request.FromTrashedSource, time.Now().UnixMilli())
}
