package app

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ownsPrivatePage is whether the page is one of the person's own private
// pages, whose access is theirs by owning it rather than by a share.
func ownsPrivatePage(app core.App, actorID, pageID string) (bool, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return ownsPrivatePageRecord(page, actorID), nil
}

func ownsPrivatePageRecord(page *core.Record, actorID string) bool {
	owner := page.GetString(privatePageOwnerField)
	return actorID != "" && owner == actorID && owner != leafenSystemAuthorID && page.GetString("teamspace_id") == ""
}

// errPrivateOwnerLeaveKeepsFullAccess is the owner's "나가기" while nobody
// else has full access to the page: leaving would leave a page nobody could
// share again, nor, with no other share, open — the workspace's owners
// included — so it says what to do first, as the share window does.
var errPrivateOwnerLeaveKeepsFullAccess = refuse(errPublicMutationLastFullAccess,
	"you are the only one with full access to the page: give someone else full access first, or move the page to the trash")

// leaveOwnPrivatePage is "나가기" on a page of one's own private pages that
// heads one's shared pages: one shared with others, or one left under a page
// one no longer opens once that page moved into someone else's private
// pages. As leaving a share asks nothing, this takes the owner's own access
// to the page off — their role on it set to none, the page unlinked from the
// one above first where it follows it — while someone else keeps full
// access to it, as the share window's change of their own row does
// (ownerKeepsSomeoneWithFullAccess); it is refused otherwise. The page is
// gone from their sidebar once the server has answered, and the others its
// shares name keep it.
func leaveOwnPrivatePage(event *core.RequestEvent, actorID, pageID string) error {
	change := func(txApp core.App) error {
		current, err := authorizePublicMutationReader(txApp, actorID, pageID)
		if err != nil {
			return err
		}
		if !ownsPrivatePageRecord(current.Page, actorID) {
			return errPageShareLeaveNoOwnShare
		}
		if err := ownerKeepsSomeoneWithFullAccess(txApp, current.Workspace.WorkspaceID, pageID, actorID, errPrivateOwnerLeaveKeepsFullAccess); err != nil {
			return err
		}
		stored, err := loadStoredPublicMutationState(txApp, pageID)
		if errors.Is(err, sql.ErrNoRows) {
			stored = storedPublicMutationState{WorkspaceID: current.Workspace.WorkspaceID, PageID: pageID}
		} else if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := auditPageSharing(txApp, current, now, func() error {
			return writePagePrivateOwnerRole(txApp, current, pageAccessRoleNone, now)
		}); err != nil {
			return err
		}
		next := stored
		next.Revision, next.UpdatedBy, next.UpdatedAt = stored.Revision+1, actorID, now.UnixMilli()
		// Unlinking may have given the page a web link of its own.
		if next.ShareLinkID == "" {
			if err := txApp.DB().NewQuery(`
				SELECT COALESCE((SELECT [[id]] FROM {{leafen_public_share_links}}
					WHERE [[workspace_id]]={:workspaceId} AND [[root_page_id]]={:pageId} AND [[root_container_id]]='' LIMIT 1), '')
			`).Bind(dbx.Params{"workspaceId": current.Workspace.WorkspaceID, "pageId": pageID}).Row(&next.ShareLinkID); err != nil {
				return err
			}
		}
		return storePublicMutationState(txApp, stored.Revision, next)
	}
	authorization, err := authorizePublicMutationReader(event.App, actorID, pageID)
	if err != nil {
		return publicMutationRouteError(event, err, "leave")
	}
	release := acquireProductOperationLock(publicMutationLockNamespace, authorization.Workspace.WorkspaceID+"\x00"+pageID)
	defer release()
	// A key's call asks its person only for a change that would be made
	// (user_key_acting_ask.go).
	if err := rehearseBeforeAsking(event, change); err != nil {
		return publicMutationRouteError(event, err, "leave")
	}
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	if err := event.App.RunInTransaction(change); err != nil {
		return publicMutationRouteError(event, err, "leave")
	}
	return event.NoContent(http.StatusNoContent)
}
