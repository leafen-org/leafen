package app

import (
	"net/http"
	"regexp"
	"strings"
)

// A browser extension is a program its person added to their browser, and the
// browser names it in the origin of what it sends: a scheme of its own, which
// no web page has, and the extension's id. The desktop app's own server
// answers one as any server does — it connects as an agent does, its person
// allowing it in the app's window, and comes with its key from then on — but
// for what the app's window and pages alone do with no key: signing in, the
// first setup, a restore, a move, a form's or a public page's visitor
// (extensionAnswered). What an extension runs inside a web page comes with
// that page's origin, and is turned away with every other site's.

// extensionIDs are the browsers' schemes for extensions, each with the form of
// its ids: Chrome's (and those made from it) 32 letters from a to p, the
// others' a UUID.
var extensionIDs = map[string]*regexp.Regexp{
	"chrome-extension":     regexp.MustCompile(`^[a-p]{32}$`),
	"moz-extension":        extensionUUID,
	"safari-web-extension": extensionUUID,
}

var extensionUUID = regexp.MustCompile(`^[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)

// isBrowserExtensionOrigin says whether an origin is a browser extension's, as
// a browser writes it: one of the schemes, in small letters, and an id of its
// form with nothing before or after — no port, path or longer host.
func isBrowserExtensionOrigin(origin string) bool {
	scheme, id, found := strings.Cut(origin, "://")
	form := extensionIDs[scheme]
	return found && form != nil && form.MatchString(id)
}

// extensionConnects are the routes at which a program with no key yet connects
// — with a code its person gave it, or by asking them, who allows it with one —
// or sends the file its key was given an address for: an extension connects
// there as at any server. They are all of the routes for whoever holds what a
// call carries (routeOwnCredential) that an extension may change something at.
var extensionConnects = map[string]bool{
	"POST /mcp/connection-codes/exchange": true,
	"POST /mcp/device-connections":        true,
	"POST /mcp/device-connections/token":  true,
	"POST /mcp-file-uploads/{token}":      true,
}

// extensionAnswered says whether the desktop app's own server answers an
// extension's request here. It reads what anyone may, and changes what the
// key it carries may; the other routes that take a change from someone not
// signed in (routePublic, routeOwnCredential) are for the app's own pages
// alone, whatever the request carries, and so is one added later until it is
// named above. OAuth's own, where an extension asks to connect, are no routes
// of the API's, and the services ask for a key, or a secret in the address,
// themselves.
func extensionAnswered(request *http.Request) bool {
	if localOwnerWindowRoute(request.URL.Path) {
		return false
	}
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	method, path, _ := strings.Cut(request.Pattern, " ")
	path, native := strings.CutPrefix(path, apiRoot)
	if !native || extensionConnects[method+" "+path] {
		return true
	}
	class := routeClassOf(method, path)
	return class != routePublic && class != routeOwnCredential
}
