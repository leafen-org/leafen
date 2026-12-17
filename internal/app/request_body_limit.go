package app

import (
	"fmt"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// A request whose body is longer than its route takes — 32 MiB, or the
// route's own limit — is refused (413). The router's own refusal of one is
// in the form of no API here and says no amount, so it is given in the form
// of the place it came to (refuseInOwnForm), saying how much may be sent: a
// client of a service, of an MCP server, of the Notion-compatible API or of
// OAuth's endpoints reads the error of that alone, and the documents' API's
// client Leafen's error. One whose length says so is refused before any of
// it is read; one that says no length is refused the same way once it has
// grown past the limit as its route read it (request_body_overrun.go).

// errorCodeRequestTooLarge answers a request whose body is longer than its
// route takes.
const errorCodeRequestTooLarge = "LEAFEN_REQUEST_TOO_LARGE"

// registerRequestBodyLimit puts the server's limit in the place of the
// router's, for every route that has none of its own.
func registerRequestBodyLimit(event *core.ServeEvent) {
	event.Router.Bind(requestBodyLimit(apis.DefaultMaxBodySize))
}

// RouteBodyLimit is a route's limit of most bytes, as requestBodyLimit: the
// organization features' routes are held by it as the core's are.
func RouteBodyLimit(most int64) *hook.Handler[*core.RequestEvent] {
	return requestBodyLimit(most)
}

// requestBodyLimit is the router's limit of most bytes with the refusal of a
// longer body in the form of the place it came to; 0 holds it to none. Every
// route's limit is this one, so each says how much it takes.
func requestBodyLimit(most int64) *hook.Handler[*core.RequestEvent] {
	return bodyLimitRefusing(most, func(event *core.RequestEvent) error { return refuseRequestTooLarge(event, most) })
}

// bodyLimitRefusing is the router's limit of most bytes (apis.BodyLimit,
// whose place it takes on a route or a router it is bound to) answering a
// longer body with refuse, whether its length says so or it runs past the
// limit as it is read; 0 holds it to none.
func bodyLimitRefusing(most int64, refuse func(*core.RequestEvent) error) *hook.Handler[*core.RequestEvent] {
	limit := apis.BodyLimit(most)
	held := limit.Func
	limit.Func = func(event *core.RequestEvent) error {
		if most <= 0 {
			return held(event)
		}
		if event.Request.ContentLength > most {
			return refuse(event)
		}
		return answerBodyOverrun(event, most, refuse, held)
	}
	return limit
}

// refuseRequestTooLarge refuses a request whose body is longer than the most
// bytes its route takes.
func refuseRequestTooLarge(event *core.RequestEvent, most int64) error {
	return refuseInOwnForm(event, serverRefusal{
		status: http.StatusRequestEntityTooLarge, code: errorCodeRequestTooLarge,
		message: "The request is too large: its body may hold " + requestBodyAmount(most) + " at most.",
		stage:   "admission", position: diagnosticSourcePosition(1),
	})
}

// requestBodyAmount is how much a body may hold, in words: 32 MiB, 1 GiB.
func requestBodyAmount(bytes int64) string {
	for _, unit := range []struct {
		size int64
		name string
	}{{1 << 40, "TiB"}, {1 << 30, "GiB"}, {1 << 20, "MiB"}, {1 << 10, "KiB"}} {
		if bytes < unit.size {
			continue
		}
		if tenths := bytes * 10 / unit.size; tenths%10 != 0 {
			return fmt.Sprintf("%d.%d %s", tenths/10, tenths%10, unit.name)
		}
		return fmt.Sprintf("%d %s", bytes/unit.size, unit.name)
	}
	return fmt.Sprintf("%d bytes", bytes)
}
