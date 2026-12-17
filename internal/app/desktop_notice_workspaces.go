package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The workspaces the desktop app's menu bar asks the person's notices for
// (desktop_notices.go): every workspace they are in and every one they are a
// guest in, by ID alone, read as the workspace switcher reads them — a window
// of workspaces at a time, no page read. It answers the person's own
// sign-in whatever the server's workspace lists for other servers are set
// to: those lists hold names and unread marks for another server's page,
// and the same sign-in's start (/bootstrap) reads these workspaces anyway,
// with every page the person sees after them (the menu bar had walked that
// whole start for the IDs, and on an account with many pages never got
// through it in an ask's time).

type desktopNoticeWorkspacesResponse struct {
	Workspaces []string `json:"workspaces"`
	// Services says the server gives the other services' notices to an ask
	// that names services=1 (desktop_notice_services.go): one ask each round,
	// with no workspace if the person has none.
	Services bool   `json:"services"`
	About    string `json:"about"`
}

const desktopNoticeWorkspacesAbout = "workspaces are the IDs of every workspace you are in or a guest in, " +
	"to name in GET /account/desktop-notices (at most 64 an ask); services says that an ask naming services=1 " +
	"(one ask each round, with no workspace if there are none) brings the other services' notices too."

func listDesktopNoticeWorkspacesRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	// Read once the jobs touching the person's workspaces are done, as the
	// switcher's list is: one just made or joined is among them.
	if ready, err := ensureBootstrapVisibilityProjectionReadiness(
		event, user.Id, errorCodeCommentNotificationInboxFailed, "Couldn't load the notification list.", "desktop-notices",
	); !ready {
		return err
	}
	members, guests, err := loadSwitcherWorkspaces(event.App, user.Id)
	if err != nil {
		return notificationInboxAPIError(event, err)
	}
	response := desktopNoticeWorkspacesResponse{Workspaces: []string{}, Services: true, About: desktopNoticeWorkspacesAbout}
	for _, row := range append(members, guests...) {
		// The ones the switcher lists: an app's own workspace isn't one.
		if row.AppInstallID == "" {
			response.Workspaces = append(response.Workspaces, row.ID)
		}
	}
	return event.JSON(http.StatusOK, response)
}
