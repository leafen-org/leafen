package app

import (
	"net/http"
	"net/url"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An authorize address — Leafen's own (/oauth/authorize) and the
// Notion-compatible one (/v1/oauth/authorize) — is opened in the person's
// browser, never read by the app itself. A request it can't follow and
// can't send back either, because its client isn't one this server knows or
// the address to return to isn't one the client registered, is shown in
// Leafen as a card saying why with "취소" (web AuthorizationFailedPage),
// naming the client ID, where the browser showed the error's JSON before.
// One it can send back
// goes back to the app with OAuth's error and the request's state (RFC 6749
// 4.1.2.1), for the app to say.

const authorizeFailedParam = "authorizeFailed"

// Why an authorize request couldn't go on, as the card says it.
const (
	authorizeFailedClient   = "client"
	authorizeFailedRedirect = "redirect"
	// No room for another agent app on the server now.
	authorizeFailedCapacity = "capacity"
)

// showAuthorizeFailure sends the person to the card saying why.
func showAuthorizeFailure(event *core.RequestEvent, reason string) error {
	event.Response.Header().Set("Cache-Control", "no-store")
	destination := &url.URL{Path: "/"}
	destination.RawQuery = url.Values{authorizeFailedParam: []string{reason}}.Encode()
	return event.Redirect(http.StatusSeeOther, destination.String())
}

// sendAuthorizeErrorBack sends the person back to the app with OAuth's
// error and the request's state; an address that can't carry it is shown
// as one not registered.
func sendAuthorizeErrorBack(event *core.RequestEvent, redirectURI, code, state string) error {
	target, err := notionOAuthErrorRedirect(redirectURI, code, state)
	if err != nil { // dropped read: no database read; an address that can't carry the error is one not registered
		return showAuthorizeFailure(event, authorizeFailedRedirect)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.Redirect(http.StatusSeeOther, target)
}

// mcpOAuthAuthorizeRefusal names OAuth's error for a request to Leafen's
// own authorize address its handler refused, for its client: a response type
// other than code, a resource this server doesn't serve, a scope the
// resource doesn't grant, or else invalid_request (PKCE other than S256, a
// state missing or longer than 1024).
func mcpOAuthAuthorizeRefusal(request *http.Request, scopeGranted bool) string {
	query := request.URL.Query()
	switch {
	case query.Get("response_type") != "code":
		return "unsupported_response_type"
	case !mcpOAuthResourceKnown(request, mcpRequestedResource(request, query.Get("resource"))):
		return "invalid_target"
	case !scopeGranted:
		return "invalid_scope"
	}
	return "invalid_request"
}
