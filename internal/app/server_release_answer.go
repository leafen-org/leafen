package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The release this server runs, for a signed-in person's app. The Mac and
// Windows app draws the pages with the screens it carries, so a server newer
// than the app may make addresses and answers those screens don't know yet:
// the app asks this as it signs in and, while the server's release comes
// after its own, says so in a small band whose button updates the app in
// place (desktop/update_server_newer.go, web AppUpdateNotice). Only a
// signed-in person is told (its route class), as the server says its release
// nowhere public.
func registerServerReleaseRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/server-release", readServerRelease)
}

func readServerRelease(event *core.RequestEvent) error {
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, map[string]string{"release": ReleaseVersion()})
}
