package app

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page write's refusal answered as the table says (page_write_refusal.go):
// on Leafen's routes, and to an agent's tools.

// webError is the refusal as Leafen's routes say it, an error a content
// change's error writer (writeGraphError) answers as answerPageWriteRefusal
// does.
func (refusal pageWriteRefusal) webError() error {
	switch refusal.reason {
	case pageWriteViewOnly:
		message := "You can only view this page."
		if refusal.item {
			message = "You can view this database row but not change it."
		}
		return &graphRequestError{status: http.StatusForbidden, code: errorCodePermissionDenied, message: message}
	case pageWriteInTrash:
		if refusal.item && refusal.itself {
			return graphPreconditionError(errorCodeDatabaseRowPageInTrash, "Restore the database row before editing it.")
		}
		return pageInTrashError()
	case pageWriteLocked, pageWriteDLP:
		return refusal.cause
	case pageWriteBusy:
		return refusalOnPage(pageBusyError(refusal.busy), refusal.heldPageID)
	case pageWriteNoItem:
		return &graphRequestError{status: http.StatusNotFound, code: errorCodePropertyNotFound, message: "Property not found."}
	}
	return graphNotFoundError()
}

// answerPageWriteRefusal answers a route's refused write: a busy page names
// itself and what holds it, and a refusal of a page other than the one the
// route's address names (the page a file is added to) names that page — a
// lock's in its own words, as the editor's; stage names a DLP refusal's
// check.
func answerPageWriteRefusal(event *core.RequestEvent, refusal pageWriteRefusal, stage string) error {
	switch refusal.reason {
	case pageWriteBusy:
		return answerPageHeld(event, refusal.heldPageID, refusal.busy)
	case pageWriteDLP:
		return writeDLPPolicyError(event, refusal.cause, stage)
	}
	if refusal.reason != pageWriteNoItem && refusal.pageID != strings.TrimSpace(event.Request.PathValue("pageId")) {
		apiErrorAbout(event, &apiErrorTarget{Kind: "page", ID: refusal.pageID})
	}
	if refusal.reason == pageWriteLocked {
		return answerLockRefusal(event, refusal.cause)
	}
	var request *graphRequestError
	if !errors.As(refusal.webError(), &request) {
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	}
	return apiError(event, request.status, request.code, request.message)
}

// answerPageWrite answers err, which refused the person a write to pageID,
// by the table; ok false for an err the table has no reason for, which the
// route answers its own way.
func answerPageWrite(event *core.RequestEvent, personID, pageID string, err error, wantsItem bool, stage string) (bool, error) {
	refusal, askErr := pageWriteRefusalOf(event.App, personID, pageID, err, wantsItem)
	if askErr != nil {
		return true, askErr
	}
	if refusal.reason == pageWriteNotRefused {
		return false, nil
	}
	return true, answerPageWriteRefusal(event, refusal, stage)
}

// answerItemWriteRefusal answers a database item's change — its lock, look,
// values, sharing or archive — refused to someone who only views it, or for
// the trash — the item's own, its database's or a page's above them — as the
// table answers a change of its body; ok false for any other err, which the
// item's route answers its own way: an item out of the person's reach as not
// found.
func answerItemWriteRefusal(event *core.RequestEvent, personID, rowID string, err error, stage string) (bool, error) {
	if err == nil || !pageWriteTrashRefusal(err) && !errors.Is(err, errDatabaseRowPageNotFound) {
		return false, nil
	}
	refusal, askErr := pageWriteRefusalOf(event.App, personID, rowID, err, false)
	if askErr != nil {
		return true, askErr
	}
	if refusal.reason != pageWriteInTrash && refusal.reason != pageWriteViewOnly {
		return false, nil
	}
	return true, answerPageWriteRefusal(event, refusal, stage)
}

// mcpPageWriteTarget is what an agent's tool wrote to, as its refusal names
// it: what ("the page that file is on"; "" for the page, or the database
// item, the tool named), what it does once it may ("replace its file"), and
// the tool's own answers to a page it doesn't reach and to a page that is
// no database item.
type mcpPageWriteTarget struct {
	what, then        string
	unreached, noItem error
}

// mcpError is the refusal as an agent's tool says it. A reason is told only
// for a page the connection reaches; any other is the tool's unreached.
func (refusal pageWriteRefusal) mcpError(app core.App, authority mcpAuthority, target mcpPageWriteTarget) error {
	switch refusal.reason {
	case pageWriteUnreached:
		return target.unreached
	case pageWriteBusy:
		if mcpPageHeld(app, authority, refusal.heldPageID) == "" {
			return target.unreached
		}
		return mcpPageBusy(refusal.busy)
	}
	if page, err := findRecordRemembered(app, pagesCollection, refusal.pageID); storageFailure(err) {
		return failedBecause(errMCPToolFailed, err)
	} else if err != nil || !mcpAuthorityReachesPage(app, authority, page) {
		return target.unreached
	}
	if refusal.workspaceID != "" {
		if _, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: refusal.workspaceID}, permissionWorkspaceRead); err != nil {
			return mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
		}
	}
	what := target.what
	if what == "" {
		what = "that page"
		if refusal.item {
			what = "that database item"
		}
	}
	switch refusal.reason {
	case pageWriteViewOnly:
		return mcpViewOnly(what)
	case pageWriteInTrash:
		if refusal.itself {
			return mcpInvalid("%s is in the trash: restore it first (notion-restore-pages), then %s", what, target.then)
		}
		return mcpInvalid("%s is under a page or database in the trash: restore that first (notion-restore-pages), then %s", what, target.then)
	case pageWriteLocked:
		return mcpPageLocked(refusal.cause, what, target.then)
	case pageWriteDLP:
		return mcpDLPError(refusal.cause)
	case pageWriteNoItem:
		return target.noItem
	}
	return target.unreached
}

// mcpPageWrite is err, which refused an agent's write to pageID, as its
// tool says it by the table; ok false for an err the table has no reason
// for, which the tool says its own way.
func mcpPageWrite(app core.App, authority mcpAuthority, pageID string, err error, wantsItem bool, target mcpPageWriteTarget) (bool, error) {
	refusal, askErr := pageWriteRefusalOf(app, authority.PrincipalID, pageID, err, wantsItem)
	if askErr != nil {
		return true, failedBecause(errMCPToolFailed, askErr)
	}
	if refusal.reason == pageWriteNotRefused {
		return false, nil
	}
	return true, refusal.mcpError(app, authority, target)
}

// mcpPageBodyTarget is a page's body, as a refusal to change it names it:
// one out of reach is the tool's to name (mcpNamedRefusal).
var mcpPageBodyTarget = mcpPageWriteTarget{then: "change it", unreached: errMCPCantChange}

// errMCPPageLocked is an agent's write a page's lock refused, under the
// editor's code (pageFileWrite).
var errMCPPageLocked = errors.New(errorCodePageLocked)

// mcpPageLocked is a lock's refusal as an agent's tool says it: what is
// locked, and that a person who can edit it unlocks it on the page — for
// everyone, or only for themselves — before the tool may do what it was
// asked; a database's own lock in its own words.
func mcpPageLocked(cause error, what, then string) error {
	if isDatabaseLockedError(cause) {
		return mcpGraphReason(errMCPToolInvalid, cause)
	}
	return fmt.Errorf("%w: %s is locked, so its files stay as they are: once a person who can edit it unlocks it on the page "+
		"(for everyone, or only for themselves), %s", errMCPPageLocked, what, then)
}
