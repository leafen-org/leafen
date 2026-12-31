package app

import (
	"net/http"
	"net/url"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Some addresses carry a credential in their query — a collaboration
// socket's session token, an app hook's token, a one-time ticket, the code and
// state a login at another service comes back with, the signature of a file's
// link — because a browser socket or an outside service can't send a header.
// The request log records the address, and the one it was asked from, after
// the handler has read them, so this replaces those values first: the log
// keeps that there was a token, not the token. What a service says of a login
// it refused goes too: it is whatever the address was written with.
var requestLogRedactedQuery = []string{"token", "ticket", "code", "state", "login", "request", "access_token", "samlCompletion", "sig",
	"error_description"}

// requestLogRedactedParts are the parts of a path that carry one: a frame with
// no origin sends nothing with what it asks for but its address
// (frame_routes.go), and what a take link holds is opened by its address alone
// (take_links.go). The name after a file's pass goes too, a person's file's.
var requestLogRedactedParts = map[string]bool{"{ticket}": true, "{pass}": true, "{name}": true, "{token}": true}

// redactedRoutes are the frames' routes with such parts, each by its parts,
// the page a device code opens, which logs a browser in, and a take link's own.
var redactedRoutes = sync.OnceValue(func() [][]string {
	routes := [][]string{strings.Split(deviceCodePagePath+"{ticket}", "/")}
	for _, path := range []string{takeLinkPagePath, apiRoot + publicTakeAboutPath, apiRoot + publicTakeFilePath} {
		routes = append(routes, strings.Split(path, "/"))
	}
	for _, route := range frameRoutes() {
		_, path, _ := strings.Cut(route, " ")
		parts := strings.Split(path, "/")
		for _, part := range parts {
			if requestLogRedactedParts[part] {
				routes = append(routes, parts)
				break
			}
		}
	}
	return routes
})

// redactRequestLogPath replaces what a frame's address carries in its path.
func redactRequestLogPath(address *url.URL) {
	parts := strings.Split(address.Path, "/")
	for _, route := range redactedRoutes() {
		if !routeHolds(route, parts) {
			continue
		}
		for at, part := range route {
			if requestLogRedactedParts[part] {
				parts[at] = "redacted"
			}
		}
		address.Path, address.RawPath = strings.Join(parts, "/"), ""
		return
	}
}

// routeHolds says whether a path's parts are a route's: its words where it has
// words, anything where it has a name, and any more after a name of the rest.
func routeHolds(route, parts []string) bool {
	for at, part := range route {
		switch {
		case at >= len(parts):
			return false
		case strings.HasSuffix(part, "...}"):
			return true
		case !strings.HasPrefix(part, "{") && part != parts[at]:
			return false
		}
	}
	return len(route) == len(parts)
}

func redactRequestLogQuery(event *core.RequestEvent) error {
	err := event.Next()
	if event.Request == nil || event.Request.URL == nil {
		return err
	}
	redactRequestLogAddress(event.Request.URL)
	redactRequestLogReferer(event.Request.Header)
	return err
}

// redactRequestLogAddress replaces what an address carries, in its path and its query.
func redactRequestLogAddress(address *url.URL) {
	redactRequestLogPath(address)
	if address.RawQuery == "" {
		return
	}
	query := address.Query()
	changed := false
	for _, name := range requestLogRedactedQuery {
		if query.Has(name) {
			query.Set(name, "redacted")
			changed = true
		}
	}
	if changed {
		address.RawQuery = query.Encode()
	}
}

// redactRequestLogReferer does so with the page a request was made from, which
// the log keeps beside its address: a page a login came back to asks for more
// with its own address there.
func redactRequestLogReferer(header http.Header) {
	from := header.Get("Referer")
	if from == "" {
		return
	}
	address, err := url.Parse(from)
	if err != nil {
		header.Set("Referer", "redacted")
		return
	}
	redactRequestLogAddress(address)
	header.Set("Referer", address.String())
}
