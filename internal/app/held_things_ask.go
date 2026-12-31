package app

import (
	"fmt"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An agent that turns on what came in shut asks its person every time, and
// the question says where each thing goes, whole: the agent may have read in
// someone else's page that it should. With another place by the time it is
// answered, the person is asked again.

var heldOpensLine = mcpWords{"보내거나 여는 곳: %s", "Where it goes: %s"}

// sayHeldOpens has a key's call that still asks its person say where what it
// turns on goes (askBeforeActing).
func sayHeldOpens(event *core.RequestEvent, places []heldPlace) {
	pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk)
	if !ok {
		return
	}
	for _, place := range places {
		for _, thing := range append([]heldThing{place.Thing}, place.Steps...) {
			for _, to := range thing.To {
				if !slices.Contains(pending.heldOpens, to) {
					pending.heldOpens = append(pending.heldOpens, to)
				}
			}
		}
	}
}

// heldOpensTo is where what the call still to be asked about turns on goes.
func heldOpensTo(event *core.RequestEvent) []string {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		return pending.heldOpens
	}
	return nil
}

// heldOpensLines say so, a place a line and every one, in the language; more
// than a question says isn't asked about (untold).
func heldOpensLines(places []string, language string) []string {
	lines := make([]string, 0, len(places))
	for _, place := range places {
		lines = append(lines, fmt.Sprintf(heldOpensLine.in(language), saidWhole(place)))
	}
	return lines
}
