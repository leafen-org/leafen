package app

import (
	"net/http"
	"slices"
	"strings"
)

// What a request does — read or write — is one rule for the server and the
// web: a GET, a HEAD or an OPTIONS reads by its method, and the routes
// contracts/reads-sent-as-posts.json names read though they go as a POST
// (readRoutesSentAsPosts), for what an address can't carry or for their
// size. The web reads the same list (web/src/lib/readRequests.ts), so a
// read the data-epoch guard lets through is never refused on the device as
// a write, nor a write let through there that the guard refuses. A read-only
// key may call them too (userKeyWritesThatRead). Every guard that tells a
// read from a change asks it: the request limits, which count a change as
// heavier (request_limits.go); the turns a change waits for and its answer
// when done (request_admission.go); a person's change the work behind waits
// for (write_lane.go) and the work a change wakes (the visibility
// projection, the share graphs' upkeep); an app's budget, which counts a
// change as heavier (app_platform_budget.go); and a server that takes no
// changes of its own — a standby, one whose data moved, a primary that can't
// reach its backup place — which lets reads through
// (server_changes_elsewhere.go). A
// service's routes read as the service says (serviceRequestReads), and an
// app's endpoints by the methods a service's requests read by: a file
// program walking an app's WebDAV folders reads them as it does a service's.

var readRouteSentAsPost = func() map[string]bool {
	routes := make(map[string]bool, len(readRoutesSentAsPosts))
	for _, path := range readRoutesSentAsPosts {
		routes[path] = true
	}
	return routes
}()

// routeReads is whether a call to a native route, by its method and its
// path below apiRoot as the router names it, reads.
func routeReads(method, path string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	return method == http.MethodPost && readRouteSentAsPost[path]
}

// requestReads is whether a request reads: on a service's route as the
// service says, at an app's endpoint by its method as a service's request
// without a rule of its own, elsewhere by the route the router matched it to
// (a request no route matched is a write, as its method says).
func requestReads(request *http.Request) bool {
	if service, mounted := serviceOfRoute(request.URL.Path); mounted {
		return serviceRequestReads(service, request)
	}
	if strings.HasPrefix(request.URL.Path, appEndpointAddressPrefix) {
		return slices.Contains(serviceReadMethods, request.Method)
	}
	pattern := request.Pattern
	if _, path, hasMethod := strings.Cut(pattern, " "); hasMethod {
		pattern = path
	}
	return routeReads(request.Method, strings.TrimPrefix(pattern, apiRoot))
}
