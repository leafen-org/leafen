package app

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// A service that is on again at a start is yet to hear what happened to the
// server's accounts while it was off (service_switch_waits.go), and does so
// by the rule one turned on while the server serves goes by
// (service_turn_on.go): till it has heard all of it, nobody reaches it and
// nothing of it runs by itself, so that no one meets a person deleted
// meanwhile, nor is sent what they had left to be sent. The rest of the
// server answers at once. Whoever asks for the service waits at its door —
// for a moment: a thousand accounts take about a second — as it is on, and
// anything else its screens, a sync program or an agent would be told would
// be wrong. What happens to accounts meanwhile waits with the rest, in order.
//
// One that fails to take something in is asked again, and after a few times
// opened all the same, as it was chosen to be on and people work in it: the
// rest it is told behind them, again and again until it has heard.

// errServiceCatchingUp is a service that didn't catch up while a request for it waited.
var errServiceCatchingUp = errors.New("the service hasn't heard yet what it missed while it was off")

const serviceCatchingUpStoreKey = "leafen.serviceCatchingUp:"

const (
	// serviceCatchUpAgain is how long after a failure it is told again, twice
	// as long each time up to serviceCatchUpAgainMost.
	serviceCatchUpAgain     = time.Second
	serviceCatchUpAgainMost = 30 * time.Minute
	// serviceCatchUpHeldFor is how many failures its door stays closed for.
	serviceCatchUpHeldFor = 4
)

// chooseCatchingUp notes, as the server starts, the services on now that have
// something waiting, before their files open.
func chooseCatchingUp(app core.App) error {
	waiting := []string{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[service]] FROM {{` + serviceAccountWaitsTable + `}}
		WHERE [[kind]] NOT IN (` + serviceArrivalKinds + `)`).Column(&waiting); err != nil {
		return err
	}
	for _, service := range mountedServices {
		app.Store().Remove(serviceCatchingUpStoreKey + service.Name)
	}
	behind := []string{}
	for _, service := range servicesOn() {
		if hearsOfAccounts(service) && slices.Contains(waiting, service.Name) && !slices.Contains(behind, service.Name) {
			app.Store().Set(serviceCatchingUpStoreKey+service.Name, make(chan struct{}))
			behind = append(behind, service.Name)
		}
	}
	datafiles.BeginLater(behind)
	return nil
}

// hearsOfAccounts says whether a service is told what happens to accounts.
func hearsOfAccounts(service Service) bool {
	return service.AccountChanged != nil || service.Departure.Leave != nil
}

// catchingUp is closed once a service that is catching up has caught up; nil
// for one that isn't.
func catchingUp(app core.App, service string) chan struct{} {
	caught, _ := app.Store().Get(serviceCatchingUpStoreKey + service).(chan struct{})
	return caught
}

// hearsNow says whether a service is told of an account's event as it
// happens, rather than finds it among what waited for it.
func hearsNow(app core.App, service string) bool {
	return ServiceOn(service) && catchingUp(app, service) == nil
}

// servicesHearing are the services told of an account's event as it happens.
func servicesHearing(app core.App) []Service {
	return slices.DeleteFunc(slices.Clone(servicesOn()), func(service Service) bool { return !hearsNow(app, service.Name) })
}

// serviceCaughtUp waits until a service has caught up, and says so; false when
// ctx ended first, or the server began to stop. request, which it is asked
// for, holds none of the server's turns meanwhile (whileWaiting): the rest of
// the server goes on.
func serviceCaughtUp(ctx context.Context, app core.App, request *http.Request, service string) bool {
	caught := catchingUp(app, service)
	if caught == nil {
		return true
	}
	heard := false
	return whileWaiting(request, func() {
		select {
		case <-caught:
			heard = !serverStopping(app)
		case <-ctx.Done():
		}
	}) && heard
}

// catchServicesUp has each service that is catching up told what waited for
// it, behind the start, and each, once it hears, who came by its invitations
// and it has yet to take in (service_arrivals.go).
func catchServicesUp(app core.App) {
	for _, service := range servicesOn() {
		caught := catchingUp(app, service.Name)
		if caught == nil && service.Invitations.Arrived != nil {
			tellArrivalsKept(app, service.Name)
		}
		// A service of several paths hears by one of them.
		if caught == nil || !hearsOfAccounts(service) {
			continue
		}
		opened := false
		open := func() {
			if !opened {
				opened = true
				app.Store().Remove(serviceCatchingUpStoreKey + service.Name)
				close(caught)
				datafiles.BeginNow(service.Name)
				tellArrivalsKept(app, service.Name)
			}
		}
		if datafiles.Maintenance(service.Name) != nil {
			// Its file isn't open: it hears once a start opens it.
			open()
			continue
		}
		if !serverBackgroundOf(app).run("a service told what waited while it was off", func(ctx context.Context) {
			catchServiceUp(ctx, app, service, open)
			if !opened {
				// The server stops: who waits at its door is told so.
				close(caught)
			}
		}) {
			close(caught)
		}
	}
}

// catchServiceUp tells a service what waited for it, and calls open once it
// has heard, or failed to serviceCatchUpHeldFor times.
func catchServiceUp(ctx context.Context, app core.App, service Service, open func()) {
	for failures, again := 1, serviceCatchUpAgain; ; failures, again = failures+1, min(2*again, serviceCatchUpAgainMost) {
		err := guardedError(app, service.Name+" told what waited", func() error {
			// Most of it while accounts still change, and the last of it with them held a moment.
			if err := tellServiceWaits(ctx, app, service); err != nil {
				return err
			}
			serviceAccountNews.Lock()
			defer serviceAccountNews.Unlock()
			if err := tellServiceWaits(ctx, app, service); err != nil {
				return err
			}
			open()
			return nil
		})
		if err == nil || ctx.Err() != nil {
			return
		}
		app.Logger().Warn("leafen: a service on again wasn't told what happened to an account while it was off; it is told again",
			"service", service.Name, "failures", failures, "error", err)
		if failures == serviceCatchUpHeldFor {
			serviceAccountNews.Lock()
			open()
			serviceAccountNews.Unlock()
		}
		if !waitUnlessStopped(ctx, again) {
			return
		}
	}
}
