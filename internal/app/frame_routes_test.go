package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A frame with no origin of its own says its origin is "null", as any
// sandboxed page anywhere can: the desktop app's own server answers it only
// a read at a route the one list names, and a service names only reads of
// its own paths there.
func TestOriginlessFramesReachOnlyTheirRoutes(t *testing.T) {
	screen := "GET /a/{slug}/_/ui/{ticket}/{file...}"
	set := newFrameRouteSet([]string{screen, "GET /a/_platform/rooms/{room}", documentPreviewFrameRoute})
	for _, each := range []struct {
		method, path string
		reaches      bool
	}{
		{http.MethodGet, "/a/team-quiz/_/ui/ticket/app.js", true},
		{http.MethodHead, "/a/team-quiz/_/ui/ticket/index.html", true},
		{http.MethodGet, "/a/_platform/rooms/room-1", true},
		{http.MethodGet, apiRoot + documentPreviewPath + "preview.js", true},
		{http.MethodPost, "/a/team-quiz/_/ui/ticket/app.js", false},
		{http.MethodGet, "/a/team-quiz/_/info", false},
		{http.MethodGet, "/a/team-quiz/_/ui/ticket/../../info", false},
		{http.MethodGet, "/a/_platform/api/apps", false},
		{http.MethodGet, apiRoot + "/local-owner/session", false},
	} {
		request := httptest.NewRequest(each.method, "http://127.0.0.1:43210"+each.path, nil)
		if set.has(request) != each.reaches {
			t.Errorf("%s %s reaches=%v, want %v", each.method, each.path, !each.reaches, each.reaches)
		}
	}

	for _, route := range []string{"GET " + apiRoot + "/pages/{id}", "POST /a/{slug}/_/ui/{ticket}/{file...}", "GET /a/", "GET /a/{slug"} {
		if !frameRouteRefused(Service{Name: "probe", Prefix: "/a/", FrameRoutes: []string{route}}) {
			t.Errorf("a service opened %q to frames with no origin", route)
		}
	}
	if !frameRouteRefused(Service{Name: "probe", Prefix: "/a/", FrameRoutes: []string{screen, screen}}) {
		t.Error("a service named a frame route twice")
	}
	if frameRouteRefused(Service{Name: "probe", Prefix: "/a/", FrameRoutes: []string{screen}}) {
		t.Error("a service's own screen files were refused as a frame route")
	}
}

func frameRouteRefused(service Service) (refused bool) {
	defer func() { refused = recover() != nil }()
	checkServiceFrameRoutes(service)
	return false
}
