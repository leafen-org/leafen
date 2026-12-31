package app

import (
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// refusePeopleComeBack turns away, before anything reads it, a call this
// server makes for an installed app with people's email addresses in it
// (internal/outbound/people.go) that comes in at the server itself. The app
// never has those addresses, and it would read them here: at an endpoint or a
// webhook of its own, a page plugin's, or in a channel it posts to.
func refusePeopleComeBack(event *core.RequestEvent) error {
	if !outbound.ComesBack(event.Request) {
		return event.Next()
	}
	return refuseInOwnForm(event, serverRefusal{status: http.StatusForbidden, code: "LEAFEN_APP_PEOPLE_COME_BACK",
		message: "People's email addresses don't go from this server to itself.", position: diagnosticSourcePosition(1)})
}
