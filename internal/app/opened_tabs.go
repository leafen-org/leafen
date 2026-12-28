package app

import (
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/pressedtabs"
)

// The tabs the server's own screens open as their person presses, for a page
// whose address comes a moment later — a login elsewhere, a file just made
// (shared-web/src/tabAhead.ts) — wait at an address of the server's, and are
// sent on by it (internal/pressedtabs): GET /opened-tabs/<tab> is the tab's
// own, and POST /opened-tabs/<tab> {"address"} its page's word of where it
// goes.
//
// A screen no one is signed in to opens them too, so neither asks who it is of:
// a tab goes on for the browser that opened it alone, by the mark its page left.

const (
	openedTabsPath = "/opened-tabs/{tab}"
	// A longer address goes on from the page itself: some servers in front of
	// Leafen's take no longer line in an answer's head.
	maxOpenedTabAddress = 3000
)

var openedTabs pressedtabs.Tabs

func registerOpenedTabRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+openedTabsPath, openedTab)
	event.Router.POST(apiRoot+openedTabsPath, sendOpenedTab)
}

func openedTab(event *core.RequestEvent) error {
	name := event.Request.PathValue("tab")
	event.Response.Header().Set("Cache-Control", "no-store")
	if !pressedtabs.Key(name) {
		return apiError(event, http.StatusNotFound, errorCodeAPIRouteNotFound, "This server has no such API.")
	}
	// It waits for its page, not for the server.
	giveTurnsBack(event.Request)
	openedTabs.Serve(event.Response, event.Request, "", name)
	return nil
}

type openedTabAddress struct {
	Address string `json:"address"`
}

type openedTabSent struct {
	// Sent says the server sends the tab there; false leaves it to the page.
	Sent bool `json:"sent"`
}

func sendOpenedTab(event *core.RequestEvent) error {
	input := openedTabAddress{}
	if err := event.BindBody(&input); err != nil || !openedTabGoes(input.Address) {
		return event.JSON(http.StatusOK, openedTabSent{})
	}
	return event.JSON(http.StatusOK, openedTabSent{Sent: openedTabs.Sends(event.Request, "", event.Request.PathValue("tab"), input.Address)})
}

// openedTabGoes says a tab may be sent to an address: a web page's, or a path of this server's.
func openedTabGoes(address string) bool {
	if address == "" || len(address) > maxOpenedTabAddress {
		return false
	}
	parsed, err := url.Parse(address)
	if err != nil || parsed.User != nil {
		return false
	}
	if parsed.Scheme == "" {
		return parsed.Host == "" && strings.HasPrefix(address, "/") && !strings.HasPrefix(address, "//") && !strings.Contains(address, `\`)
	}
	return (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != ""
}
