package app

import (
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// tellSignInsEnded has everything the server holds open for people one of
// whose sign-ins ended read it again at once: the socket each of their
// screens holds (person_open_socket.go), and each service's own open
// connections (Service.SignInsEnded). Left to their next look, the screens
// of someone a directory turned off, or who logged a device out, went on
// hearing what came for half a minute more. Which of a person's sign-ins
// ended is each one's own to read: the others go on. Called once the change
// is saved (endSignInWaits).
func tellSignInsEnded(app core.App, owners map[string]struct{}) {
	openScreens.Lock()
	for owner := range owners {
		for screen := range openScreens.byUser[owner] {
			select {
			case screen.asked <- struct{}{}:
			default:
			}
		}
	}
	openScreens.Unlock()
	userIDs := slices.Sorted(maps.Keys(owners))
	for _, service := range servicesOn() {
		if service.SignInsEnded != nil {
			runGuarded(app, service.Name+" logins ended", func() { service.SignInsEnded(userIDs) })
		}
	}
}
