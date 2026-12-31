package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// formAnswerAuthority is a form's own door to its database's page: an answer
// a form takes for a member of its workspace or anyone with its web link
// goes in by the form's grant, not by one person's reach. Opening the form
// to them was the grant, made by one who could edit the database, and the
// form keeps taking answers wherever its database is moved — under another
// member's private page, into a teamspace its maker never joined — a
// members' form whose database the owner moved into their own private
// pages takes the answers of its maker, who can no longer open it, and
// shows no one a warning.
//
// Asked as a person instead — the workspace's first owner, in whose name
// its data is kept — every answer was refused while the form still opened:
// that account has no part in another member's private pages, nor in a
// page an owner moved there, and the visitor was told the form had closed.
//
// The grant is the system's on the form's page alone (systemJobSubject),
// under the fences a page's state and a moving workspace set for anyone;
// the answer it lets in is the one row the form's questions make
// (submitFormResponse), its relations still read as its respondent offered
// them. A guest answers a members' form as their own page access lets them,
// not by this door.
func formAnswerAuthority(app core.App, link storedFormLink) (pageAuthorization, error) {
	if err := refuseHeldForm(app, link); err != nil {
		return pageAuthorization{}, err
	}
	if err := formPageOpen(app, link); err != nil {
		return pageAuthorization{}, err
	}
	workspace, err := findRecordRemembered(app, workspacesCollection, link.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAuthorization{}, errFormNotFound
	}
	if err != nil {
		return pageAuthorization{}, err
	}
	if workspace.GetString("owner") != link.Owner {
		return pageAuthorization{}, errFormNotFound
	}
	// One whose workspace is on another server by now says so (form_moved.go),
	// with the authority to read it, for what else keeps it from who asked.
	permission, moved := permissionWorkspaceWrite, error(nil)
	if err := workspaceMoveFence(app, link.WorkspaceID, pageAccessRoleEdit); err != nil {
		if moved = refuseMovedForm(app, link); moved == nil {
			return pageAuthorization{}, refusedUnlessStorage(errFormNotFound, err)
		}
		permission = permissionWorkspaceRead
	}
	authorization, err := systemJobSubjectFor(workspace).authorizePageBody(app, link.PageID, permission)
	if err != nil {
		return pageAuthorization{}, refusedUnlessStorage(errFormNotFound, err)
	}
	if authorization.Workspace.OwnerID != link.Owner || authorization.Workspace.WorkspaceID != link.WorkspaceID {
		return pageAuthorization{}, errFormNotFound
	}
	return authorization, moved
}
