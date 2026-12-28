package app

import (
	"fmt"
	"net/http"
	"strings"
)

// Some of the server's screens run in a frame with no origin of its own
// (sandbox, never the server's origin): an installed app's screen, a page
// plugin's, the document preview. What such a frame asks the server for
// says its origin is "null", as a sandboxed page anywhere can, so the
// routes it may reach that way are named in one list: where it
// reads its files — at an address only its person was given, or the same
// public files for everyone — and where it opens its rooms, by a ticket of
// their own. Such a frame carries no one's sign-in, and nothing at these
// routes reads one. The desktop app's own server, which answers only its
// own pages, answers "null" at these routes and nowhere else
// (local_owner.go). A new kind of frame opens there by naming its routes:
// the documents' own (documentsFrameRoutes), a service's in its FrameRoutes.

// frameRoutes are the documents' frames' routes and every mounted service's,
// on or off: who reads them reads them once, as the server starts, and one
// off answers nothing there until it is turned on.
func frameRoutes() []string {
	routes := documentsFrameRoutes()
	for _, service := range mountedServices {
		routes = append(routes, service.FrameRoutes...)
	}
	return routes
}

// documentsFrameRoutes are the documents' own: the document preview's
// files, and a page plugin's files and rooms where the build has them
// (appFrameRoutes).
func documentsFrameRoutes() []string {
	return append([]string{documentPreviewFrameRoute}, appFrameRoutes()...)
}

// frameRouteSet matches a request against frame routes as the server's
// router reads a route: a read (GET, or HEAD, which GET's route takes) at a
// path in its clean form that one of them matches. A path that would be
// cleaned or redirected first matches none.
type frameRouteSet struct {
	mux *http.ServeMux
}

// frameRouteMark is what each frame route leads to in the set's mux, so a
// match tells itself from the mux's own redirects and refusals.
type frameRouteMark struct{}

func (*frameRouteMark) ServeHTTP(http.ResponseWriter, *http.Request) {}

var framesRoute = &frameRouteMark{}

func newFrameRouteSet(routes []string) frameRouteSet {
	set := frameRouteSet{mux: http.NewServeMux()}
	named := map[string]bool{}
	for _, route := range routes {
		if !named[route] {
			named[route] = true
			set.mux.Handle(route, framesRoute)
		}
	}
	return set
}

// has says whether a request is a frame's read at one of the set's routes.
func (set frameRouteSet) has(request *http.Request) bool {
	if set.mux == nil || request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	handler, _ := set.mux.Handler(request)
	return handler == http.Handler(framesRoute)
}

// checkServiceFrameRoutes refuses a frame route that isn't a read of a path
// under the service's prefix, as an http.ServeMux pattern names it
// ("GET /a/{slug}/_/ui/{ticket}/{file...}"), or one named twice: a service
// opens only its own frames' routes to a frame with no origin.
func checkServiceFrameRoutes(service Service) {
	named := map[string]bool{}
	for _, route := range service.FrameRoutes {
		method, path, ok := strings.Cut(route, " ")
		if !ok || method != http.MethodGet || !strings.HasPrefix(path, service.Prefix) || path == service.Prefix ||
			named[route] || !frameRouteParses(route) {
			panic(fmt.Sprintf("leafen: service %q can't open %q to frames with no origin: a frame route is a GET of a path under %q, named once",
				service.Name, route, service.Prefix))
		}
		named[route] = true
	}
}

// frameRouteParses says whether a route is a pattern a mux takes.
func frameRouteParses(route string) (parses bool) {
	defer func() {
		if recover() != nil {
			parses = false
		}
	}()
	http.NewServeMux().Handle(route, framesRoute)
	return true
}
