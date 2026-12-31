package app

import (
	"errors"
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who deletes a page in the trash for good. What can't be undone is the
// workspace's owner's, and in their own private pages the person's whose
// they are: nobody else may open those, the workspace's owner among them, so
// nobody else could delete one before its 30 days there end. Anyone else who
// may change a page, one with its full access too, puts it in the trash and
// brings it back.
//
// It takes the page's full access and, as its move elsewhere and to the trash
// do (page_move_access.go), leave to edit where the page is — the page it is
// in, or the teamspace it tops: a page only its place's people may put in the
// trash isn't lost for good by a workspace's owner it was shared with alone,
// in full. Its place is asked as it stands, in the trash or not: a page
// deleted for good on its own after the page it is in went there, or a
// database's item whose page holds it, goes by the same rule. Bringing it
// back takes less (page_trash_restore_access.go).
//
// One judgement for every road a person's deletion takes — a page, an item
// or a template of a database, a database — the app's trash and a trashed
// page's band, which are told before the press (deleteClosed), a key's or an
// agent's call, refused before its person is asked, and emptying the trash,
// which leaves what it refuses there. The system's own work — the trash's 30
// days ending — asks no one, what a person's own work leaves behind to be
// cleared away asks where it is alone (clearingOwnWork), and the workspace's
// content console keeps its own judgement
// (administrator_workspace_content_actions.go).

// errPageDeletionForGoodClosed is a deletion for good refused to one with the
// page's full access who may not edit where it is, with why (refuse).
var errPageDeletionForGoodClosed = fmt.Errorf("the page's place refuses its deletion for good: %w", permissionDenied())

// errPageDeletionForGoodNotTheirs is one refused to someone who is neither
// the workspace's owner nor deleting from their own private pages, whatever
// their access to the page, with why (refuse).
var errPageDeletionForGoodNotTheirs = refuse(
	fmt.Errorf("the workspace keeps deletion for good to its owner: %w", permissionDenied()),
	"deleting for good is left to the workspace's owner and, in someone's own private pages, to them; restoring it takes edit access")

const (
	pageDeletionForGoodAboveReason     = "deleting a page for good takes leave to edit the page it is in"
	pageDeletionForGoodTeamspaceReason = "deleting a page for good from the top of a teamspace takes leave to edit in that teamspace"
)

// clearingOwnWork is a person whose own work clears away what it left behind:
// a page they started and left with nothing in it (page_drafts.go), the
// copies an import of theirs is done with. It is as much theirs to clear as
// it was to make, so who deletes for good isn't asked; where the page is, is.
type clearingOwnWork struct{ personAccessSubject }

// authorizePageDeletionForGood authorizes the subject to delete the page for
// good: its full access and, a person's, the workspace's leave and the
// page's place's.
func authorizePageDeletionForGood(app core.App, subject pageAccessSubject, pageID string) (pageAuthorization, error) {
	authorization, err := subject.authorizePage(app, pageID, permissionWorkspaceOwner)
	if err != nil {
		return pageAuthorization{}, err
	}
	switch subject := subject.(type) {
	case personAccessSubject:
		if err := refuseDeletionForGoodNotTheirs(app, subject.actorID(), authorization.Page); err != nil {
			return pageAuthorization{}, err
		}
	case clearingOwnWork:
	default:
		return authorization, nil
	}
	page, actorID := authorization.Page, subject.actorID()
	closed, err := pageAboveInTrashClosedTo(app, actorID, page)
	if err != nil || !closed {
		return authorization, err
	}
	reason := pageDeletionForGoodTeamspaceReason
	if page.GetString("parent_id") != "" {
		reason = pageDeletionForGoodAboveReason
	}
	return pageAuthorization{}, refuse(errPageDeletionForGoodClosed, "%s", reason)
}

// refuseDeletionForGoodNotTheirs refuses, with why, a deletion for good to
// someone the workspace leaves none to where the page is — for an item or a
// template of a database and for a database, the page that holds it: they
// neither own the workspace nor the private pages the page is among.
func refuseDeletionForGoodNotTheirs(app core.App, actorID string, page *core.Record) error {
	workspaceID := page.GetString("workspace")
	if _, err := authorizeWorkspace(app, actorID, workspaceID, permissionWorkspaceOwner); err == nil || !isPermissionDenied(err) {
		return err
	}
	if !ownsPrivatePageRecord(page, actorID) {
		return errPageDeletionForGoodNotTheirs
	}
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if err != nil {
		return err
	}
	if holds, err := privatePageOwnerHolds(app, actorID, workspace); err != nil || holds {
		return err
	}
	return errPageDeletionForGoodNotTheirs
}

// refuseDatabaseDeletionForGood is refuseDeletionForGoodNotTheirs by the ID
// of the page that holds the database, its items and its templates.
func refuseDatabaseDeletionForGood(app core.App, actorID, holderID string) error {
	holder, err := findRecordRemembered(app, pagesCollection, holderID)
	if err != nil {
		return err
	}
	return refuseDeletionForGoodNotTheirs(app, actorID, holder)
}

// authorizeDatabaseRowDeletionForGood authorizes the person to delete an item
// of a database in the trash for good, as a page is judged: its full access,
// the workspace's leave, and leave to change its database, which one given
// the item alone hasn't.
func authorizeDatabaseRowDeletionForGood(app core.App, actorID, rowID string) (databaseRowPageAuthority, error) {
	authority, err := authorizeDatabaseRowPageInTrash(app, actorID, rowID, permissionWorkspaceOwner)
	if err != nil {
		return authority, err
	}
	if err := refuseDatabaseDeletionForGood(app, actorID, authority.ContainerPageID); err != nil {
		return authority, err
	}
	_, err = authorizeRowDatabase(app, actorID, authority, permissionWorkspaceWrite)
	if isPermissionDenied(err) && pageAccessHeld(err) == "" {
		return authority, refuse(errPageDeletionForGoodClosed, "deleting an item of a database for good takes leave to edit the database")
	}
	return authority, err
}

// authorizeTrashedSourceRowDeletionForGood is
// authorizeDatabaseRowDeletionForGood for an item in the trash with its data
// source, for which the page that held its database answers.
func authorizeTrashedSourceRowDeletionForGood(app core.App, actorID, rowID string) (databaseRowPageAuthority, trashedSourceSent, error) {
	authority, sent, err := trashedSourceRowAuthoritySent(app, actorID, rowID, permissionWorkspaceOwner)
	if err == nil {
		err = refuseDatabaseDeletionForGood(app, actorID, authority.ContainerPageID)
	}
	return authority, sent, err
}

// databaseRowsDeletedForGoodBy is which of the items in the trash the person
// may delete for good, what each asks read for all of them at once.
func databaseRowsDeletedForGoodBy(app core.App, actorID string, rowIDs []string) ([]string, error) {
	app = withAccessMemo(app)
	if err := primeRelationRowsRemembered(app, rowIDs); err != nil {
		return nil, err
	}
	if err := primePageShareRoles(app, actorID, rowIDs); err != nil {
		return nil, err
	}
	theirs := []string{}
	for _, rowID := range rowIDs {
		_, err := authorizeDatabaseRowDeletionForGood(app, actorID, rowID)
		if errors.Is(err, errDatabaseRowPageNotFound) && !errors.Is(err, errDatabaseRowPageReadOnly) {
			_, _, err = authorizeTrashedSourceRowDeletionForGood(app, actorID, rowID)
		}
		switch {
		case err == nil:
			theirs = append(theirs, rowID)
		case !errors.Is(err, errDatabaseRowPageNotFound) && !isPermissionDenied(err):
			return nil, err
		}
	}
	return theirs, nil
}

// databaseRowDeletionForGoodClosedTo is pageDeletionForGoodClosedTo for an
// item of a database held by the page holderID, or a template of one, in the
// trash.
func databaseRowDeletionForGoodClosedTo(app core.App, readerID, rowID, holderID string, template, sourceInTrash bool) (string, error) {
	var err error
	switch {
	case template:
		// Its deletion takes leave to change its database first (changeDatabaseTemplateTrash).
		if _, err = authorizePageBody(app, readerID, holderID, permissionWorkspaceWrite); err == nil {
			err = refuseDatabaseDeletionForGood(app, readerID, holderID)
		}
	case sourceInTrash:
		_, _, err = authorizeTrashedSourceRowDeletionForGood(app, readerID, rowID)
	default:
		_, err = authorizeDatabaseRowDeletionForGood(app, readerID, rowID)
	}
	if errors.Is(err, errDatabaseRowPageNotFound) || errors.Is(err, errDatabaseRowPageReadOnly) {
		return pageDeletionForGoodClosedByAccess, nil
	}
	return deletionForGoodClosedBy(err)
}

// deletionForGoodRefusal is the words of the deletion for good of what is
// named refused to someone who sees it; "" for any other error.
func deletionForGoodRefusal(what string, err error) string {
	if errors.Is(err, errPageDeletionForGoodClosed) || errors.Is(err, errPageDeletionForGoodNotTheirs) {
		return refusalMessage("The "+what+" can't be deleted for good.", refusalReason(err))
	}
	return ""
}

// pageAboveInTrashClosedTo is pageAboveClosedTo for a page whose page above
// may be in the trash too. A page there still answers who may edit it; a
// database's item and a template there take no change from anyone, so the
// role the person has on it answers instead.
func pageAboveInTrashClosedTo(app core.App, actorID string, page *core.Record) (bool, error) {
	closed, err := pageAboveClosedTo(app, actorID, page)
	parentID := page.GetString("parent_id")
	if err != nil || !closed || parentID == "" {
		return closed, err
	}
	above, err := authorizePage(app, actorID, parentID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return true, nil
	}
	return err == nil && above.AccessRole < pageAccessRoleEdit, err
}

// What keeps a reader from deleting a page, or an item of a database, in the
// trash for good, on its read (deleteClosed): what they may do — their access
// to it, short of full, or the workspace, which leaves it to its owner — as
// it keeps the pages under it from them too; or, theirs to delete, where it
// is, which keeps none of those under it.
const (
	pageDeletionForGoodClosedByAccess = "access"
	pageDeletionForGoodClosedByPlace  = "place"
)

// pageDeletionForGoodClosedTo tells what keeps the reader from deleting the
// page in the trash for good, for its button to be dim before the press; ""
// for one they may.
func pageDeletionForGoodClosedTo(app core.App, readerID, pageID string) (string, error) {
	_, err := authorizePageDeletionForGood(app, personAccessSubject(readerID), pageID)
	return deletionForGoodClosedBy(err)
}

// deletionForGoodClosedBy is what the judgement of a deletion for good says
// keeps it from the person, "" for none.
func deletionForGoodClosedBy(err error) (string, error) {
	switch {
	case errors.Is(err, errPageDeletionForGoodClosed):
		return pageDeletionForGoodClosedByPlace, nil
	case isPermissionDenied(err):
		return pageDeletionForGoodClosedByAccess, nil
	}
	return "", err
}
