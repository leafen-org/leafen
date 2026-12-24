package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A guest — someone who writes no page of the workspace but those shared
// with them — sends a page they edit to the trash only from under a page
// they also edit, and archives none: "휴지통으로 이동" is dimmed where they
// only read the page above or the page tops what is shared with them, and
// there is no "보관", which is for the workspace's people. The page's menu
// reads the same rule
// (pageActionAccessContext's useGuestEditsPageAbove). Anyone's trash of a
// page under another needs that page editable too (pageAboveClosedTo); a
// database item's page is its database's, judged by the page alone. Its
// archive is refused a guest too, on its own route
// (database_row_page_archive.go), as every menu
// leaves "보관" out for them (pageReaderChrome.ts's archivesPages: a
// guest's row page "⋯", given edit or full access, has none).
func pageMetadataGuestRefusal(
	app core.App, actorID string, authorization pageAuthorization, input pageMetadataInput,
) (*pageParentRefusal, error) {
	page := authorization.Page
	if page.GetString("data_source_id") != "" {
		return nil, nil
	}
	trashing := input.InTrash && !page.GetBool("in_trash")
	archiving := input.IsArchived != nil && *input.IsArchived != pageArchived(page)
	if !trashing && !archiving {
		return nil, nil
	}
	if guest, err := workspaceGuest(app, actorID, authorization.Workspace.WorkspaceID); err != nil || !guest {
		return nil, err
	}
	if archiving {
		return refusedPlace(true, guestArchiveRefusal, false, true), nil
	}
	if parentID := page.GetString("parent_id"); parentID != "" {
		_, err := authorizePage(app, actorID, parentID, permissionWorkspaceWrite)
		if err == nil || !isPermissionDenied(err) {
			return nil, err
		}
	}
	return refusedPlace(true, "a guest moves a page to the trash only from under a page they may edit", false, true), nil
}

// guestArchiveRefusal is why a guest's archive or unarchive is refused, a
// page's or a database item's page's.
const guestArchiveRefusal = "a guest doesn't archive pages: ask a member of the workspace"

// errDatabaseRowPageGuestArchive is a guest's archive or unarchive of a
// database item's page, refused as a page's is.
var errDatabaseRowPageGuestArchive = fmt.Errorf("%s: %w", guestArchiveRefusal, permissionDenied())

// workspaceGuest reports whether the actor is a guest of the workspace: one
// who writes none of its pages but those shared with them. A workspace moved
// to another server takes no one's changes and keeps its people: they are
// asked for as its readers, whose changes are refused by the move alone
// (workspace_move_fence.go), and still export what they read there.
func workspaceGuest(app core.App, actorID, workspaceID string) (bool, error) {
	_, err := authorizeWorkspace(app, actorID, workspaceID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return true, nil
	}
	return false, err
}

// refuseDatabaseRowPageGuestArchive refuses a guest's change of a database
// item's page's archive state; one that changes nothing passes, as a retry.
func refuseDatabaseRowPageGuestArchive(app core.App, actorID string, authority databaseRowPageAuthority, archived bool) error {
	if archived == (strings.TrimSpace(authority.ArchivedAt) != "") {
		return nil
	}
	guest, err := workspaceGuest(app, actorID, authority.WorkspaceID)
	if err != nil {
		return err
	}
	if guest {
		return errDatabaseRowPageGuestArchive
	}
	return nil
}

// refuseLockedOrGuestContent refuses a content change a page's lock stops,
// for a change made in the app (refusePageLockedContent), and a guest's
// archive of a database, made anywhere.
func refuseLockedOrGuestContent(
	app core.App, ownerID string, authorization pageAuthorization, principalID string, enforceLock bool, operations []graphOperation,
) error {
	if enforceLock {
		if err := refusePageLockedContent(app, ownerID, authorization.Page, principalID, operations); err != nil {
			return err
		}
	}
	return refuseGuestDatabaseArchive(app, ownerID, principalID, authorization, operations)
}

// refuseGuestDatabaseArchive refuses a guest's content change that archives
// or unarchives an inline database: its block's "archived", which every
// menu leaves out for a guest as it leaves a page's archive
// (pageReaderChrome.ts's archivesPages), so an agent's or the API's change
// is refused as a page's is. A write that keeps the block's stored state
// passes, as a retry, and so does a block new to the page, which brings its
// own (a database moved in, or a deletion undone).
func refuseGuestDatabaseArchive(app core.App, ownerID, principalID string, authorization pageAuthorization, operations []graphOperation) error {
	if principalID == "" {
		return nil
	}
	turned := false
	for _, operation := range operations {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block == nil || block.Type != graphBlockTypeInlineDatabase {
			continue
		}
		stored, found, err := loadStoredDatabaseBlock(app, ownerID, authorization.Page.Id, block.ID)
		if err != nil {
			return err
		}
		if found && stored.Type == graphBlockTypeInlineDatabase &&
			databaseBlockContentArchived([]byte(stored.Content)) != databaseBlockContentArchived(block.Content) {
			turned = true
			break
		}
	}
	if !turned {
		return nil
	}
	if guest, err := workspaceGuest(app, principalID, authorization.Workspace.WorkspaceID); err != nil || !guest {
		return err
	}
	return &graphRequestError{
		status: http.StatusForbidden, code: errorCodePermissionDenied,
		message: "A guest doesn't archive databases. Ask a member of the workspace.",
		reason:  "a guest's write keeps an inline database's content.archived as it is stored",
	}
}

// databaseBlockContentArchived reads an inline database's archive, its
// block's "archived".
func databaseBlockContentArchived(content []byte) bool {
	value := struct {
		Archived bool `json:"archived"`
	}{}
	return len(bytes.TrimSpace(content)) > 0 && json.Unmarshal(content, &value) == nil && value.Archived
}
