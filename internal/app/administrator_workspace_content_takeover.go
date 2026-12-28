package app

import (
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A private page whose person has left the workspace keeps the shares it
// had, so no one may hold it in full any more and no one can change who has
// it, so the workspace's owner takes full access to it for themselves, kept
// in their organization's audit log. Nobody else's access changes.

// administratorContentTakeOverSQL marks such a page in the content list: a
// private page of someone who is no longer in the workspace
// (workspacePersonSQL), which the owner does not hold in full yet.
var administratorContentTakeOverSQL = `(` + administratorContentPrivateOwnerSQL + ` != ''
	AND [[page]].[[private_owner_id]] != {:personId}
	AND NOT ` + workspacePersonSQL("{:workspaceId}", "[[page]].[[private_owner_id]]") + `
	AND NOT EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[held]]
		WHERE [[held]].[[page_id]] = [[page]].[[id]] AND [[held]].[[principal_type]] = 'user'
			AND [[held]].[[principal_id]] = {:personId} AND [[held]].[[role]] = 'full_access'))`

// administratorContentPrivateOwnerSQL is whose private page a page is in the
// content list. People's database and its people's pages are the server's own
// (people_database.go), private to Leafen's author: the workspace's, no one's
// private page, so no one left them to be taken over (2026-11-16: People
// stood under "알 수 없는 사용자의 개인 페이지").
const administratorContentPrivateOwnerSQL = `(CASE WHEN [[page]].[[private_owner_id]] = '` + leafenSystemAuthorID +
	`' THEN '' ELSE COALESCE([[page]].[[private_owner_id]], '') END)`

// workspaceContentMemberPrivateSQL is a page, aliased [[page]], that is
// another person's own private page: they are in the workspace still
// (workspacePersonSQL) and it is theirs, so an owner's view of the
// workspace's content leaves it out, as their export of the workspace does.
// A private page whose person left is in it, to be taken over. The owner the
// workspace names has no membership: asked of the memberships alone, they
// read as someone who left, and the owners beside them were shown their
// private pages, to take over, and the files on them.
var workspaceContentMemberPrivateSQL = `(` + administratorContentPrivateOwnerSQL + ` NOT IN ('', {:personId})
	AND ` + workspacePersonSQL("{:workspaceId}", "[[page]].[[private_owner_id]]") + `)`

var errAdministratorContentTakeOverRefused = errors.New("administrator content take-over refused")

// errAdministratorContentTakeOverInTrash refuses a page in the trash, itself
// or with a page above it (PageInTrashPathSQL), as any change to it is
// until it is restored.
var errAdministratorContentTakeOverInTrash = errors.New("administrator content take-over in the trash")

// takeOverAdministratorWorkspacePage gives the workspace's owner full access
// to a private page whose person has left.
func takeOverAdministratorWorkspacePage(event *core.RequestEvent) error {
	actorID, workspace, ok := workspaceContentRequest(event)
	if !ok {
		return nil
	}
	page, ok := administratorContentPage(event, workspace)
	if !ok {
		return nil
	}
	change := func(txApp core.App) error {
		eligible, inTrash := false, false
		if err := txApp.DB().NewQuery(`SELECT `+administratorContentTakeOverSQL+`, `+PageInTrashPathSQL("[[page]].[[id]]")+`
			FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:pageId}`).Bind(dbx.Params{
			"pageId": page.Id, "workspaceId": workspace.ID, "personId": workspace.PersonID,
		}).Row(&eligible, &inTrash); err != nil {
			return err
		}
		if inTrash {
			return errAdministratorContentTakeOverInTrash
		}
		if !eligible {
			return errAdministratorContentTakeOverRefused
		}
		now := time.Now().UTC().UnixMilli()
		if _, err := txApp.DB().NewQuery(`
			INSERT INTO {{leafen_page_permissions}}
				([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],
				 [[created_by]],[[created_at]],[[updated_at]],[[invite_message]],[[notify_on_access]])
			VALUES ({:id},{:workspaceId},{:pageId},{:principalType},{:personId},{:role},{:personId},{:now},{:now},'',FALSE)
			ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET
				[[role]]=excluded.[[role]],[[updated_at]]=excluded.[[updated_at]],[[rule_id]]=''
		`).Bind(dbx.Params{
			"id": securityRandomID(), "workspaceId": workspace.ID, "pageId": page.Id,
			"principalType": publicMutationPrincipalUser, "personId": workspace.PersonID,
			"role": publicMutationRoleFullAccess, "now": now,
		}).Execute(); err != nil {
			return err
		}
		// The owner's own act, as the record below names it.
		recordPagePermissionsWebhookEvent(txApp, page.Id, workspace.PersonID)
		if err := recordWorkspaceContentEvent(txApp, workspace, actorID, administratorContentTakeOverPage,
			"page", page.Id, workspace.titleAsRead(txApp, page.Id, page.GetString("title"))); err != nil {
			return err
		}
		return nil
	}
	// A key's call asks its person only for a take-over that would be made
	// (user_key_acting_ask.go).
	err := rehearseBeforeAsking(event, change)
	if err == nil {
		if asked, askErr := askBeforeActing(event); asked {
			return askErr
		}
		err = event.App.RunInTransaction(change)
	}
	if errors.Is(err, errAdministratorContentTakeOverInTrash) {
		return apiError(event, http.StatusConflict, errorCodePageInTrash, pageInTrashMessage)
	}
	if errors.Is(err, errAdministratorContentTakeOverRefused) {
		return apiError(event, http.StatusConflict, errorCodeInvalidInput,
			"Only a private page of someone who left the workspace is taken over.")
	}
	if err != nil {
		return administratorContentError(event, err, "take-over")
	}
	return event.JSON(http.StatusOK, administratorWorkspaceActionResult{Status: "takenOver"})
}
