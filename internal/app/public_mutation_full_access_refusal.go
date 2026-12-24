package app

import (
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone who reads a page but hasn't full access to it — what changing or
// managing its sharing takes, the share menu letting only full access
// invite — hears that, with the access they have, rather than that its
// sharing isn't found: a member with edit access sharing a page heard
// "Public sharing settings not found." and couldn't tell a page they lack
// access to from one that isn't there (2026-12-02). One who can't read the
// page still hears it isn't found, which says nothing of a page they
// mustn't see.

// publicMutationFullAccessRefusal is a reader's refusal, holding their access.
type publicMutationFullAccessRefusal struct{ role pageAccessRole }

func (refusal publicMutationFullAccessRefusal) Error() string { return errorCodePublicMutationDenied }

// Is keeps it the not found it was to every check of one: a page's sharing
// read falls back to what its reader may read, a share left by its own
// holder to their own permission (page_share_leave.go).
func (refusal publicMutationFullAccessRefusal) Is(target error) bool {
	return target == errPublicMutationNotFound
}

// publicMutationAccessRefusal is what someone below minimum on a page
// hears: their access where they read it, else that it isn't found.
func publicMutationAccessRefusal(app core.App, actorID, pageID string, minimum pageAccessRole) error {
	if minimum <= pageAccessRoleView {
		return errPublicMutationNotFound
	}
	reader, err := authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView)
	// Held to read alone, they are below it for the hold, which is said instead (undo_hold_reading.go).
	reader = reader.apartFromHold()
	if err != nil || reader.AccessRole >= minimum {
		return errPublicMutationNotFound
	}
	return publicMutationFullAccessRefusal{role: reader.AccessRole}
}

// answerPublicMutationFullAccess answers a reader's refusal, or says it
// wasn't one.
func answerPublicMutationFullAccess(event *core.RequestEvent, err error) (bool, error) {
	refusal := publicMutationFullAccessRefusal{}
	if !errors.As(err, &refusal) {
		return false, nil
	}
	return true, apiError(event, http.StatusForbidden, errorCodePublicMutationDenied, "Sharing this page takes full access to it, "+
		"and you have "+pageAccessRoleName(refusal.role)+" access. Ask someone with full access to share it, or to give you full access.")
}

// answerItemFullAccess answers someone who opens a database item but hasn't
// full access to it, refused a change of who it is shared with, as a page's
// sharing does; ok false for any other err, or an item they can't open.
func answerItemFullAccess(event *core.RequestEvent, personID, rowID string, err error) (bool, error) {
	if !errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	authority, readErr := authorizeDatabaseRowPage(event.App, personID, rowID, permissionWorkspaceRead)
	// dropped read: words only; unread, the item isn't found, as it was refused
	if readErr != nil {
		return false, nil
	}
	role, readErr := databaseRowPageAccessRole(event.App, personID, authority)
	// dropped read: words only; unread, the item isn't found, as it was refused
	if readErr != nil || role == pageAccessRoleNone || role >= pageAccessRoleFullAccess {
		return false, nil
	}
	return true, apiError(event, http.StatusForbidden, errorCodePublicMutationDenied, "Sharing this database row takes full access to it, "+
		"and you have "+pageAccessRoleName(role)+" access. Ask someone with full access to share it, or to give you full access.")
}
