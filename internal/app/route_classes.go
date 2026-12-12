package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// routeClass is who a native route — one the product registers under
// apiRoot — is for. Every route has its class in routeClasses
// (route_classes_*.go), by its method and path as the router names them, and
// one boundary admits a call by it before the route's handler runs
// (admitRouteClass): a route for a signed-in person refuses a call without
// one, and the server's administration a person who isn't its administrator,
// whatever its handler goes on to check. The handler still decides within its
// class — the role in the workspace, page or organization a call names, the
// code or token a call carries — but a handler that forgets to ask for a
// person is no longer open to anyone. A route with no class is refused: a
// development build doesn't start with one, and a release build names it as
// it starts and answers it as no route (checkRouteClasses).
type routeClass int

const (
	routeUnclassified routeClass = iota
	// Anyone, signed in or not: what it serves is public — health, the
	// server's public settings, public pages and sites, their login walls
	// and pictures — or the handler reads whoever is signed in when someone
	// is.
	routePublic
	// Whoever holds the credential the call carries, which its handler
	// checks — a code, token, link, key, signature or password in the path,
	// query, body or a header — rather than a sign-in: signing in itself,
	// first setup, a form's answers, a socket's token in its address, an
	// identity provider's or another server's calls.
	routeOwnCredential
	// A signed-in person (a browser session or one of their connections'
	// keys), about their own account, lists and settings, or what the handler
	// finds among their own.
	routeSignedIn
	// A signed-in person in the workspace, page, row, file or job the call
	// names; the handler checks their role there.
	routeWorkspace
	// A signed-in person in the organization the call names; the handler
	// checks their role there.
	routeOrganization
	// The server's administrator, whom the boundary checks too.
	routeAdministrator
	// The server's sign-in: its administrator, or an administrator of the
	// SSO connection the call names, of whom the handler asks which
	// connections they hold (sso_connections.go); for a list, the
	// connections they hold.
	routeSSOConnection
)

// routeClassesOf gives each route, written "METHOD /path" below apiRoot as
// the router names it (methods may be several, "PUT DELETE /path"), its
// class.
func routeClassesOf(class routeClass, routes ...string) map[string]routeClass {
	classes := make(map[string]routeClass, len(routes))
	for _, route := range routes {
		methods, path, _ := strings.Cut(route, " /")
		for _, method := range strings.Fields(methods) {
			classes[method+" /"+path] = class
		}
	}
	return classes
}

// routeClassTable joins the lists into one table, and names each route two
// lists give a class, which the server's start refuses as it refuses a
// route with none (checkRouteClasses).
func routeClassTable(lists ...map[string]routeClass) (map[string]routeClass, []string) {
	table := map[string]routeClass{}
	twice := []string{}
	for _, list := range lists {
		for route, class := range list {
			if _, given := table[route]; given {
				twice = append(twice, route)
			}
			table[route] = class
		}
	}
	return table, twice
}

// routeClassOf is the class of a route by its method and path below apiRoot.
func routeClassOf(method, path string) routeClass {
	return routeClasses[method+" "+path]
}

// registerRouteClassBoundary binds the boundary after the middleware that
// finds the person a call acts as.
func registerRouteClassBoundary(event *core.ServeEvent) {
	event.Router.BindFunc(admitRouteClass)
}

// admitRouteClass is the boundary every native route's call meets once the
// person it acts as is known — a browser session (validateBrowserSession) or
// a connection's key (authenticateUserKey) — and before its handler.
func admitRouteClass(event *core.RequestEvent) error {
	method, path, hasMethod := strings.Cut(event.Request.Pattern, " ")
	if !hasMethod {
		path, method = method, ""
	}
	path, native := strings.CutPrefix(path, apiRoot)
	if !native || !strings.HasPrefix(path, "/") || path == nativeMissingRoutePath {
		return event.Next()
	}
	switch routeClassOf(method, path) {
	case routePublic, routeOwnCredential:
		return event.Next()
	case routeSignedIn, routeWorkspace, routeOrganization:
		if _, ok := authenticatedUser(event); !ok {
			return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		}
		return event.Next()
	case routeAdministrator:
		// It answers as the administration's own handlers do, and they still
		// check after it.
		administrator, ok := administratorOfRequest(event)
		if !ok {
			return nil
		}
		// A change goes in the server audit log (server_audit_administrator_changes.go).
		return auditAdministratorChange(event, administrator, method, path)
	case routeSSOConnection:
		return auditSSOConnectionChange(event, method, path)
	}
	// No class: no route, as a release build named it when it started.
	return apiError(event, http.StatusNotFound, errorCodeAPIRouteNotFound, "This server has no such API.")
}
