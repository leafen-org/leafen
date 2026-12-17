package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notionStopAnswer is what a failed request of the Notion-compatible API is
// answered when the server's stop ended it with nothing of it kept
// (endedByServerStop): what one that comes once the server is stopping is
// answered there — overloaded, with Retry-After and the wait again for a
// script that reads the body alone (refuseInOwnForm) — so its client sends
// it again to the server once it is back, rather than take its own page for
// missing, its token for no good or the request for one that fails. A
// failure of one that did keep something says the server is away, with no
// wait named: it isn't one to send again as it was. Any other answer is as
// it was.
func notionStopAnswer(event *core.RequestEvent, status int, code, message string, data map[string]any) (int, string, string, map[string]any) {
	switch {
	case endedByServerStop(event, status):
		answered, leafenCode, words := serverStopBusyAnswer(event)
		answered, code = notionAPIRefusalStatus(event, serverRefusal{status: answered, code: leafenCode})
		return answered, code, words, map[string]any{"leafen_code": leafenCode, "retry_after": requestAdmissionRetryAfter}
	case status >= http.StatusInternalServerError && event != nil && serverStopping(event.App):
		return http.StatusServiceUnavailable, notionRefusalCode(http.StatusServiceUnavailable), message, data
	}
	return status, code, message, data
}
