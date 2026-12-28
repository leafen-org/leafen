package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Why a write to a page's body, or to a file in it or in a database item's
// files property, is refused is decided here once: at the permission check
// and inside the change that saves it, on Leafen's routes and an agent's
// tools alike (2026-11-30: one database item in the trash read "You can only
// view this page." to its body and "Restore the database row before editing
// it." to its files property, and a file save refused inside its change read
// "The file couldn't be saved here." for the trash, a lock and the DLP policy
// alike), and why a database item's own routes — its lock, look, values,
// sharing and archive — are refused to someone who only views it or for the
// trash (answerItemWriteRefusal). Each reason has one answer
// (page_write_refusal_answers.go):
//
//	reason        Leafen's routes                       an agent's tools                 Notion-compatible API
//	not reached   404 LEAFEN_PAGE_NOT_FOUND             not found, as the road names it  404 object_not_found
//	view only     403 LEAFEN_PERMISSION_DENIED          "can view … but not change it"   404 object_not_found
//	in the trash  409 LEAFEN_PAGE_IN_TRASH, a database  "… in the trash: restore …"      400 validation_error
//	              item itself LEAFEN_DATABASE_ROW_PAGE_IN_TRASH
//	locked        423, the lock's refusal, to a change  LEAFEN_PAGE_LOCKED, to a file    not refused
//	              made in the editor and to a file      tool (pageFileWrite); a body
//	              saved, copied, attached or added      write isn't
//	              (pageFileWrite)
//	busy          423 LEAFEN_PAGE_BUSY, the held page   LEAFEN_PAGE_BUSY                 409 conflict_error
//	              and what holds it
//	DLP           the policy's refusal                  ORGANIZATION_DLP_POLICY_BLOCKED  403 restricted_resource
//	no item       404 LEAFEN_PROPERTY_NOT_FOUND         "page … is no database item"     400 validation_error
//
// The Notion-compatible API words its answers in the Notion API's own terms
// (the trash: notion_trash_refusal.go; DLP: notionDLPPolicyError): an
// object it can't change is one it doesn't reach, a page lock stops no API
// write, and a write met by another change is a conflict.
//
// A page out of the person's reach is never told why. One they read is told
// what stops them first: an operation holding it (they wait), viewing only
// (they ask for more), the trash (they restore it).

// pageFileWrite marks a change that writes a page's file — one saved, kept
// as a copy beside it or put in an empty file block from the app that opened
// it or by an agent's file tools, one added to a page from a preview or as
// the library's new document, a database item's files property's file saved
// or copied so. A page's files are its content: its lock keeps them as they
// are on every road that writes them, as it keeps the editor's changes (the
// table's locked row), for whoever it holds — not someone who unlocked it for
// themselves. Only the Notion-compatible API writes them by access alone.
func pageFileWrite(hooks contentGraphMutationHooks) contentGraphMutationHooks {
	hooks.EnforcePageLock = true
	return hooks
}

type pageWriteReason int

const (
	pageWriteNotRefused pageWriteReason = iota
	pageWriteUnreached
	pageWriteViewOnly
	pageWriteInTrash
	pageWriteLocked
	pageWriteBusy
	pageWriteDLP
	pageWriteNoItem
)

// pageWriteRefusal is why a write to a page was refused, by the table.
type pageWriteRefusal struct {
	reason pageWriteReason
	pageID string
	// heldPageID is the page an operation holds, busy what holds it: the
	// page, or the page holding a database item's database.
	heldPageID, busy string
	// item is a database item; itself, the page or item itself in the
	// trash, not a page above it or its database.
	item, itself bool
	// cause is the lock's or the DLP policy's refusal, as it was made.
	cause error
	// workspaceID is the workspace of a page the person reads.
	workspaceID string
}

// pageWriteRefusalOf says why err refused the person a write to pageID —
// at the permission check or inside the change — or that no reason of the
// table did (refusal.reason pageWriteNotRefused), which the road answers its
// own way. wantsItem is a road naming a database item's files property. A
// storage failure comes back as it is.
func pageWriteRefusalOf(app core.App, personID, pageID string, err error, wantsItem bool) (pageWriteRefusal, error) {
	refusal := pageWriteRefusal{pageID: pageID}
	var held *pageBusyRefusal
	switch {
	case err == nil:
		return refusal, nil
	case storageFailure(err):
		return refusal, err
	case isDLPPolicyDecisionError(err):
		refusal.reason, refusal.cause = pageWriteDLP, err
		return refusal, nil
	case isLockRefusal(err):
		refusal.reason, refusal.cause, refusal.item = pageWriteLocked, err, wantsItem
		return refusal, nil
	case errors.As(err, &held):
		refusal.reason, refusal.busy, refusal.heldPageID = pageWriteBusy, held.reason, pageID
		if heldPage, busy := pageWriteHeld(app, personID, pageID); busy != "" {
			refusal.heldPageID, refusal.busy = heldPage, busy
		}
		return refusal, nil
	case pageWriteTrashRefusal(err):
		return pageWriteRefusalAsked(app, personID, pageID, wantsItem, true)
	case isPermissionDenied(err), errors.Is(err, errDatabaseRowPageNotFound), graphRefusalCode(err) == errorCodePageNotFound:
		return pageWriteRefusalAsked(app, personID, pageID, wantsItem, false)
	}
	return refusal, nil
}

// pageWriteTrashRefusal is a refusal made for the trash: a page's, or a
// database item's.
func pageWriteTrashRefusal(err error) bool {
	code := graphRefusalCode(err)
	return errors.Is(err, errDatabaseRowPageInTrash) || code == errorCodePageInTrash || code == errorCodeDatabaseRowPageInTrash
}

// graphRefusalCode is a content refusal's code, "" for any other error.
func graphRefusalCode(err error) string {
	var request *graphRequestError
	if errors.As(err, &request) {
		return request.code
	}
	return ""
}

// pageWriteHeld is the page an operation holds for the person's write to
// pageID — the page, or the page holding a database item's database, whose
// change saves the item's files — and what holds it; "" busy for none.
func pageWriteHeld(app core.App, personID, pageID string) (string, string) {
	if busy := pageBusyForMember(app, personID, pageID); busy != "" {
		return pageID, busy
	}
	// dropped read: words only; unread, the item isn't said to be held
	if row, err := loadDatabaseRowPageAuthority(app, pageID); err == nil && row.ContainerPageID != "" {
		if busy := pageBusyForMember(app, personID, row.ContainerPageID); busy != "" {
			return row.ContainerPageID, busy
		}
	}
	return "", ""
}

// pageWriteRefusalAsked asks why the person can't write to pageID: trashed
// is a refusal made for the trash, said so when nothing before it is.
func pageWriteRefusalAsked(app core.App, personID, pageID string, wantsItem, trashed bool) (pageWriteRefusal, error) {
	refusal := pageWriteRefusal{pageID: pageID, reason: pageWriteUnreached}
	heldPage, busy := pageWriteHeld(app, personID, pageID)
	// Beside a database alone held there, what is in the trash is refused for that.
	if trashed && busy == pageBusyDatabaseMovingBack {
		busy = ""
	}
	// A page's body carries the changes of a database there shared alone too.
	if busy != "" && (!pageHoldLeavesReading(busy) || heldBackFrom(app, personID, pageID, heldPage, busy, pageAccessRoleEdit) ||
		heldBackToldTo(app, personID, pageID, busy)) {
		refusal.reason, refusal.heldPageID, refusal.busy = pageWriteBusy, heldPage, busy
		return refusal, nil
	}
	rowPage, err := isDatabaseRowPageRoom(app, pageID)
	if err != nil {
		return refusal, err
	}
	// One a held way back leaves to read, whose role takes no change of it
	// (undo_hold_refusals.go): asked in a write, reading it is refused as held.
	if busy != "" && (rowPage || !wantsItem) && roleApartFromHold(app, personID, pageID) >= pageAccessRoleView {
		page, err := findRecordRemembered(app, pagesCollection, pageID)
		if err == nil {
			refusal.reason, refusal.workspaceID, refusal.item = pageWriteViewOnly, page.GetString("workspace"), rowPage
		}
		return refusal, refusedUnlessStorage(nil, err)
	}
	if rowPage {
		return itemWriteRefusalAsked(app, personID, pageID, trashed)
	}
	read, err := authorizePageBody(app, personID, pageID, permissionWorkspaceRead)
	if storageFailure(err) {
		return refusal, err
	}
	if err != nil || read.Page == nil {
		return refusal, nil
	}
	refusal.workspaceID = read.Workspace.WorkspaceID
	if wantsItem {
		refusal.reason = pageWriteNoItem
		return refusal, nil
	}
	if _, err := authorizePageBody(app, personID, pageID, permissionWorkspaceWrite); storageFailure(err) {
		return refusal, err
	} else if err != nil {
		refusal.reason = pageWriteViewOnly
		return refusal, nil
	}
	inTrash, err := pageInTrashPath(app, pageID)
	if err != nil {
		return refusal, err
	}
	if inTrash || trashed {
		refusal.reason, refusal.itself = pageWriteInTrash, read.Page.GetBool("in_trash")
	}
	return refusal, nil
}

// itemWriteRefusalAsked asks why the person can't write to a database item:
// one they read — itself, or through the page holding its database while its
// data source is in the trash — they only view, or it is in the trash, itself
// or with its database or a page above that.
func itemWriteRefusalAsked(app core.App, personID, rowID string, trashed bool) (pageWriteRefusal, error) {
	refusal := pageWriteRefusal{pageID: rowID, reason: pageWriteUnreached, item: true}
	if source, sentAt, err := trashedSourceRowAuthorityAt(app, personID, rowID, permissionWorkspaceRead); storageFailure(err) {
		return refusal, err
	} else if err == nil && sentAt != 0 {
		refusal.reason, refusal.workspaceID = pageWriteInTrash, source.WorkspaceID
		return refusal, nil
	}
	row, err := authorizeDatabaseRowPageInTrash(app, personID, rowID, permissionWorkspaceRead)
	if storageFailure(err) {
		return refusal, err
	}
	if err != nil {
		return refusal, nil
	}
	refusal.workspaceID = row.WorkspaceID
	if _, err := authorizeDatabaseRowPageInTrash(app, personID, rowID, permissionWorkspaceWrite); storageFailure(err) {
		return refusal, err
	} else if err != nil {
		refusal.reason = pageWriteViewOnly
		return refusal, nil
	}
	if row.TrashedAt != 0 {
		refusal.reason, refusal.itself = pageWriteInTrash, true
		return refusal, nil
	}
	inTrash, err := pageInTrashPath(app, row.ContainerPageID)
	if err != nil {
		return refusal, err
	}
	if inTrash || trashed {
		refusal.reason = pageWriteInTrash
	}
	return refusal, nil
}

// refuseItemUnderTrash refuses a change of a database item whose database's
// page is in the trash, or under a page in it, as a change of its body is
// refused (itemWriteRefusalAsked): its lock, for everyone or for the person,
// its look, its values and who it is shared with stay as they are until that
// page is restored. Before (2026-11-30) its lock changed there while its body
// was refused. An item itself in the trash, or in a database in it, is
// refused by its own authorization.
func refuseItemUnderTrash(app core.App, authority databaseRowPageAuthority) error {
	if authority.ContainerPageID == "" {
		return nil
	}
	inTrash, err := pageInTrashPath(app, authority.ContainerPageID)
	if err != nil {
		return err
	}
	return pageInTrashErrorWhen(inTrash)
}
