package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const pageGuestLinksNotListed = "Couldn't list the guest invite links."

// listPageGuestLinksRoute is the links still usable that let someone into a
// page, for whoever may share it, newest first, a window at a time from the
// request's cursor on: every such link is listed, as each can be turned off
// only by its ID (2026-11-23: past fifty, the oldest let people in till they
// expired while neither shown nor turned off). One that lets no one in as
// things are now says why (stopped): it works again once they change, unless
// it is turned off.
func listPageGuestLinksRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	page, err := authorizePublicMutationFor(event.App, user.Id, pageID, publicMutationInput{Action: publicMutationActionGrantPermission})
	if page, err = sharingToRead(event.App, user.Id, pageID, pageAccessRoleFullAccess, page, err); err != nil {
		return pageGuestLinkRouteError(event, pageGuestLinkPageRefusal(event.App, user.Id, pageID, "listing its guest invite links", "list them", err), pageGuestLinksNotListed)
	}
	return answerPageGuestLinks(event, user.Id, `EXISTS (SELECT 1 FROM json_each([[page_ids]]) WHERE [[value]] = {:page})`,
		dbx.Params{"workspace": page.Workspace.WorkspaceID, "page": pageID})
}

// listWorkspacePageGuestLinksRoute is every link still usable into a
// workspace's pages that the reader may turn off (page_guest_link_turn_off.go):
// all of them for an owner, and their own for anyone else in it. A link was
// listed on its pages alone, and whoever wanted to know who could still come
// in opened each page's share window in turn.
func listWorkspacePageGuestLinksRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	workspace, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead)
	if err != nil {
		return pageGuestLinkRouteError(event, pageGuestLinkWorkspaceRefusal(event.App, user.Id, workspaceID, err), pageGuestLinksNotListed)
	}
	return answerPageGuestLinks(event, user.Id, `({:owner} OR [[created_by]] = {:reader})`,
		dbx.Params{"workspace": workspaceID, "reader": user.Id, "owner": workspace.Role == workspaceRoleOwner})
}

// answerPageGuestLinks answers a window of the workspace's usable links that
// which keeps to.
func answerPageGuestLinks(event *core.RequestEvent, readerID, which string, params dbx.Params) error {
	after, err := decodeTimeIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Give the nextCursor of the last list, or none to start.")
	}
	links := []storedPageGuestLink{}
	if err := event.App.DB().NewQuery(`SELECT ` + storedPageGuestLinkColumns + ` FROM {{leafen_page_guest_links}}
		WHERE [[workspace_id]] = {:workspace} AND ` + pageGuestLinkUsable + ` AND ` + which + `
			AND ({:afterId} = '' OR [[created_at]] < {:afterAt} OR ([[created_at]] = {:afterAt} AND [[id]] > {:afterId}))
		ORDER BY [[created_at]] DESC, [[id]] LIMIT {:limit}`).Bind(mergeDBParams(params, dbx.Params{
		"now": time.Now().UnixMilli(), "afterAt": after.At, "afterId": after.ID, "limit": pageGuestLinksPerWindow + 1,
	})).All(&links); err != nil {
		return pageGuestLinkRouteError(event, err, pageGuestLinksNotListed)
	}
	links, next := timeIDWindowOf(links, pageGuestLinksPerWindow, func(link storedPageGuestLink) (int64, string) { return link.CreatedAt, link.ID })
	response := pageGuestLinkListResponse{Links: []pageGuestLinkResponse{}, NextCursor: next}
	turnOff, door := newPageGuestLinkTurnOff(event.App, readerID), newPageGuestLinkDoor(event.App)
	for _, link := range links {
		revocable, err := turnOff.allows(link)
		if err != nil {
			return pageGuestLinkRouteError(event, err, pageGuestLinksNotListed)
		}
		view, err := pageGuestLinkView(event.App, readerID, link, revocable)
		if err == nil {
			view.Stopped, err = door.stopped(link)
		}
		if err != nil {
			return pageGuestLinkRouteError(event, err, pageGuestLinksNotListed)
		}
		response.Links = append(response.Links, view)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}
