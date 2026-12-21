package app

import (
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Which of a person's workspaces hold unread personal notifications, for the
// red dot the workspace switcher puts on those workspaces and on the
// sidebar's workspace mark. A workspace the person can no
// longer read is left out rather than refusing the others.

const workspaceUnreadLimit = 64

type workspaceUnreadResponse struct {
	Unread []string `json:"unread"`
}

func registerWorkspaceUnreadRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/account/workspace-unread", listWorkspaceUnreadRoute)
}

func listWorkspaceUnreadRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceIDs := event.Request.URL.Query()["workspaceId"]
	if len(workspaceIDs) == 0 || len(workspaceIDs) > workspaceUnreadLimit {
		// None named is told by the operation's query (api_error_details.go), with any name it doesn't read.
		if len(workspaceIDs) > 0 {
			apiErrorAboutOnly(event, nil, apiErrorField{Name: "?workspaceId", Problem: "more than 64 named"})
		}
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput,
			"Check ?workspaceId: name one to 64 workspaces, the parameter once for each (?workspaceId=…&workspaceId=…).")
	}
	response, err := readWorkspaceUnread(event.App, user.Id, workspaceIDs)
	if err != nil {
		return notificationInboxAPIError(event, err)
	}
	return event.JSON(http.StatusOK, response)
}

// readWorkspaceUnread counts, of the workspaces named, those where an unread
// personal notice may wait (workspacesWithUnreadNotices): the others' inboxes
// count none, and counting each whole read all of its notices, the read ones
// too.
func readWorkspaceUnread(app core.App, userID string, workspaceIDs []string) (workspaceUnreadResponse, error) {
	response := workspaceUnreadResponse{Unread: []string{}}
	named := []string{}
	for _, raw := range workspaceIDs {
		if workspaceID := strings.TrimSpace(raw); workspaceID != "" && !slices.Contains(named, workspaceID) {
			named = append(named, workspaceID)
		}
	}
	waiting, err := workspacesWithUnreadNotices(app, userID, named)
	if err != nil {
		return response, err
	}
	for _, workspaceID := range waiting {
		// The unread count the inbox shows, personal notifications only.
		unread, err := notificationUnreadCount(app, userID, workspaceID, true)
		if isPermissionDenied(err) {
			continue
		}
		if err != nil {
			return response, err
		}
		if unread > 0 {
			response.Unread = append(response.Unread, workspaceID)
		}
	}
	return response, nil
}
