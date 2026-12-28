package app

import (
	"context"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// For the server's administrators the start screen holds, among their places,
// a pale one for each service that was never on here: the messenger, the
// drive and the office of a new server, which begins with the pages alone
// (service_never_on.go). Pressing one says what it is and turns it on for
// everyone (administrator_service_switches.go), and it is a place like any
// other from then, right where it stood. Nobody else is told of them, and a service an
// administrator turned off isn't among them: it waits in "앱 관리". A server
// whose environment names its services offers none, as nothing there turns
// one on.

// accountStartScreenOffered is a service offered: its name for itself and for
// the person, how many of the places on the screen stand before it (those
// hidden aside), and in Needs the one that comes on with it, where that is off.
type accountStartScreenOffered struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	At    int    `json:"at"`
	Needs string `json:"needs,omitempty"`
}

// startScreenOffered are the services a person's start screen offers, in the
// order they stand there (order): none to anyone but an administrator.
func startScreenOffered(ctx context.Context, app core.App, userID string, order []string, places []accountStartScreenPlace) []accountStartScreenOffered {
	if servicesFromEnvironment().set || len(servicesTurnedOff()) == 0 {
		return nil
	}
	administrator, err := isAdministrator(app, userID)
	// dropped read: an offer only; unread, the start screen comes without it this time
	if err != nil || !administrator {
		return nil
	}
	stored, err := loadServiceSwitches(app)
	if err != nil {
		app.Logger().Warn("leafen: the services the start screen offers weren't read", "error", err)
		return nil
	}
	offered, before := []accountStartScreenOffered{}, 0
	for _, id := range order {
		if slices.ContainsFunc(places, func(place accountStartScreenPlace) bool { return place.ID == id && !place.Hidden }) {
			before++
			continue
		}
		at := slices.IndexFunc(switchedServices(), func(service Service) bool { return service.Name == id })
		if at < 0 || ServiceOn(id) || !stored.neverOn[id] {
			continue
		}
		service := switchedServices()[at]
		one := accountStartScreenOffered{ID: id, Name: serviceNameFor(ctx, app, id, userID), At: before}
		if service.Needs != "" && !ServiceOn(service.Needs) {
			one.Needs = service.Needs
		}
		offered = append(offered, one)
	}
	return offered
}
