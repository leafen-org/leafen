package app

import (
	"cmp"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// GET /notifications: a tab of the person's inbox (notification_inbox_tab.go)
// across their workspaces (person_read_across_workspaces.go) — how many
// the tab holds and how many are unread, in all and in each workspace, and
// its newest notifications in all of them, newest first, each naming its
// workspace: what a workspace's own inbox answers for it, with the same
// ?state=, ?kind=, ?scope= and ?limit=. It has no cursor: a workspace's own
// inbox reads on past the first window.

func registerNotificationInboxAcrossRoute(event *core.ServeEvent) {
	event.Router.Route(notificationInboxAcrossMethod, apiRoot+notificationInboxAcrossPath, listNotificationInboxAcrossRoute)
}

func listNotificationInboxAcrossRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	settledOwnNotices(event.App, user.Id)
	query := event.Request.URL.Query()
	limit, tab, err := readNotificationInboxTab(query.Get("limit"), query.Get("scope"), query.Get("state"), query.Get("kind"))
	if err == nil && strings.TrimSpace(query.Get("cursor")) != "" {
		err = refuse(errNotificationInboxInvalid,
			"a list across workspaces has no cursor: read one workspace's further at /workspaces/{workspaceId}/notifications")
	}
	if err != nil {
		return notificationInboxAPIError(event, err)
	}
	workspaces, unreached, err := readAcrossWorkspaces(event, user.Id, errNotificationInboxInvalid)
	if err != nil {
		return notificationInboxAPIError(event, err)
	}
	response := notificationInboxAcrossResponse{Items: []notificationInboxRecord{}, ActorProfiles: []commentActorProfile{},
		Workspaces: []notificationInboxAcrossWorkspace{}, Unreached: unreached}
	profiles, read := map[string]commentActorProfile{}, []string{}
	for _, workspace := range workspaces {
		page := notificationInboxResponse{}
		err := runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
			var readErr error
			page, readErr = readNotificationInboxFilteredSnapshotInTransaction(txApp, user.Id, workspace.ID, limit, tab, notificationInboxCursor{})
			return readErr
		})
		if isPermissionDenied(err) {
			response.Unreached = append(response.Unreached, workspace.ID)
			continue
		}
		if err != nil {
			return notificationInboxAPIError(event, err)
		}
		for _, item := range page.Items {
			item.WorkspaceID = workspace.ID
			response.Items = append(response.Items, item)
		}
		for _, profile := range page.ActorProfiles {
			profiles[profile.UserID] = profile
		}
		response.HasMore = response.HasMore || page.HasMore
		response.Total += page.Total
		response.UnreadCount += page.UnreadCount
		response.Workspaces = append(response.Workspaces, notificationInboxAcrossWorkspace{ID: workspace.ID, Name: workspace.Name,
			Total: page.Total, UnreadCount: page.UnreadCount})
		read = append(read, workspace.ID)
	}
	// Newest first, as each workspace's inbox lists them.
	at := func(item notificationInboxRecord) time.Time {
		occurred, _ := time.Parse(time.RFC3339Nano, item.OccurredAt)
		return occurred
	}
	slices.SortStableFunc(response.Items, func(left, right notificationInboxRecord) int {
		return cmp.Or(at(right).Compare(at(left)), cmp.Compare(right.ID, left.ID))
	})
	if len(response.Items) > limit {
		response.Items, response.HasMore = response.Items[:limit], true
	}
	for _, item := range response.Items {
		if profile, known := profiles[item.ActorID]; known {
			response.ActorProfiles = append(response.ActorProfiles, profile)
			delete(profiles, item.ActorID)
		}
	}
	noteAcrossWorkspacesRead(event, read)
	noteWordsGiven(event.App, contentReaderOf(event.App, user.Id), response.Items, noticePageWords)
	return event.JSON(http.StatusOK, response)
}
