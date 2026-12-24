package v3

import (
	"slices"
	"testing"
)

// Every route the drive answers says what it is to an app's place
// (place_routes.go): one added without that is closed, and named here until it
// is written, so that no route opens to apps, or shows their files, unthought.
func TestEveryRouteSaysWhatItIsToAnAppsPlace(t *testing.T) {
	w := newLinkWorld(t)
	answered := w.api.Routes()
	for _, pattern := range answered {
		if _, written := placeRouteOf(pattern); !written {
			t.Errorf("%s isn't among placeRoutes: write whether an app's own account asks it, and what it shows of apps' files", pattern)
		}
	}
	for pattern := range placeRoutes {
		if !slices.Contains(answered, pattern) {
			t.Errorf("placeRoutes has %s, which the drive doesn't answer", pattern)
		}
	}
	// What an app's account asks, whole: a route added to it is a door opened.
	runs := []string{}
	for pattern, route := range placeRoutes {
		if route.runs {
			runs = append(runs, pattern)
		}
		if route.guests && !route.runs || route.shows && route.tells {
			t.Errorf("%s says two things of itself: %+v", pattern, route)
		}
	}
	slices.Sort(runs)
	want := []string{"DELETE /drive/v3/files/{fileId}/permissions/{permissionId}", "GET /drive/v3/files", "GET /drive/v3/files/generateIds", "GET /drive/v3/files/{fileId}",
		"GET /drive/v3/files/{fileId}/permissions", "PATCH /drive/v3/files/{fileId}", "PATCH /upload/drive/v3/files/{fileId}", "POST /drive/v3/files",
		"POST /drive/v3/files/{fileId}/copy", "POST /drive/v3/files/{fileId}/permissions", "POST /upload/drive/v3/files", "PUT /upload/drive/v3/files", "PUT /upload/drive/v3/files/{fileId}"}
	if !slices.Equal(runs, want) {
		t.Errorf("an app's account asks %q, not %q", runs, want)
	}
}
