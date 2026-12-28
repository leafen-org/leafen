package app

import (
	"fmt"
	"io/fs"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/web"
)

// Many people come from one address at once: a class or an office opens one
// guest link together. The server's limits count a request no one signs by
// its address, so what each of their browsers asks for on the way in — the
// page's own files, the app's, a room's socket — added up as if one person
// asked for it all, and of two hundred people ninety got in. What needn't
// be counted as one person's isn't:
//
//   - a screen's build files, the pages' or a service's, aren't counted;
//   - what a frame with no origin reads (frame_routes.go) — an app's screen
//     files and its rooms' sockets, each opened by the ticket in its address,
//     for those signed in and guests alike — is counted by itself, widely;
//   - a guest whose session stands is counted as themself at the guests'
//     routes, as someone signed in is, with everyone at their address
//     together at requestLimitHiddenShare times as many: sessions are opened
//     with a link, and many of one program's must buy no more than that.

// requestLimitFrames is how many files and sockets frames ask for from one
// address in a minute: six hundred people opening an app of forty files.
const requestLimitFrames = 24_000

// requestBuildFile says whether a request is for a file of a screen's build
// — the pages' by its name in it, scripts, icons, the manifest and the
// offline worker's alike, or a service's —, which never changes and costs
// little to answer: counted, a browser opening many tabs for the first time
// refuses itself its screens (2026-11-05: a sign-in landed on the error card
// over a 429 for a module).
func requestBuildFile(request *http.Request) bool {
	path := request.URL.Path
	for _, service := range servicesOn() {
		if name, under := strings.CutPrefix(path, service.BuildFiles); under && service.BuildFiles != "" {
			return strings.HasPrefix(name, "assets/") || name == "app-files.json" || name == "sw.js"
		}
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead || strings.HasPrefix(path, "/api/") {
		return false
	}
	info, err := fs.Stat(web.Dist(), strings.TrimPrefix(path, "/"))
	return err == nil && !info.IsDir()
}

// checkServiceBuildFiles refuses a service's build files anywhere but in a
// folder under its prefix: what is there isn't counted.
func checkServiceBuildFiles(service Service) {
	if service.BuildFiles != "" && (!strings.HasPrefix(service.BuildFiles, service.Prefix) || !strings.HasSuffix(service.BuildFiles, "/")) {
		panic(fmt.Sprintf("leafen: service %q can't keep its build files at %q: they are in a folder under %q", service.Name, service.BuildFiles, service.Prefix))
	}
}

// pagePluginGuest names the guest of a page plugin a request at the guests'
// routes comes from, "" for none; a build without apps has none
// (app_platform_guests.go).
var pagePluginGuest = func(*http.Request) string { return "" }

// requestLimitGuest names the guest a request comes from, "" for none.
func requestLimitGuest(request *http.Request) string {
	for _, service := range servicesOn() {
		if service.Guest != nil && strings.HasPrefix(request.URL.Path, service.Prefix) {
			return service.Guest(request)
		}
	}
	return pagePluginGuest(request)
}

// requestLimitCountedAs is whom a request counts against at the server's
// limits, and whom together: requestLimitHolders, and a guest as themself.
func requestLimitCountedAs(event *core.RequestEvent) (holder, shared string) {
	if guest := requestLimitGuest(event.Request); guest != "" {
		if shared = requestLimitShare(event.Request); shared == "" {
			shared = requestLimitAddress(requestClientAddress(event.Request))
		}
		return guest, "address:" + shared
	}
	return requestLimitHolders(event)
}
