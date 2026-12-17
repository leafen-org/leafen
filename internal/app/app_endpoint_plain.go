package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The form an app's endpoints answer a refusal in (app_platform_endpoints.go),
// for the endpoints themselves and for a refusal of the whole server made
// before a request reaches them (server_changes_elsewhere.go): the programs
// there — a file manager on WebDAV, a password manager's extension — show a
// status and a line of text, and nothing answered there may act as a page.

// appEndpointPlain answers a refusal as protocol clients read it: a status
// and a line of text, sandboxed like everything served here.
func appEndpointPlain(event *core.RequestEvent, status int, message string) error {
	appEndpointHeaders(event.Response.Header())
	event.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	return event.String(status, message+"\n")
}

func appEndpointHeaders(header http.Header) {
	header.Set("Content-Security-Policy", "sandbox; default-src 'none'; frame-ancestors 'none'")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "private, no-store")
}
