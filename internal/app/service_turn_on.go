package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/datafiles"
)

// A service is turned on while the server serves, with nothing anyone does
// there cut off: no start again, as turning one off takes
// (administrator_service_switches.go). Its parts come in this order, and it
// is on for everyone only after the last:
//
//  1. its data file is kept as it was, brought up to this program and opened,
//     or made (datafiles.Wake);
//  2. its handlers are made on it, and wait behind its door (serviceDoor);
//  3. it is told what happened to the server's accounts while it was off
//     (service_switch_waits.go), so nobody deleted or renamed meanwhile
//     meets it as they were;
//  4. the choice is saved, with the audit log's line;
//  5. its door opens: servicesOn and ServiceOn hold it from one moment, for
//     its routes, its tools, the screens and all;
//  6. what it does by itself begins — messages due, other servers, webhooks,
//     what is let go of after its time —, the open screens and agents hear of
//     it, and what a service does as it first answers follows.
//
// Whatever stops it before the fifth leaves it off as it was: its files close,
// what would have run by itself never began, and whoever turned it on hears
// why. The choice is saved only once the service stands ready, so data whose
// upgrade ends the server doesn't end each start after it as well.
//
// It runs as the server's own work, one at a time: an upgrade of a large file
// outlasts the request that asked for it, whose answer then says it goes on
// (administratorService's Turning), and a server that stops ends it.

// serviceTurnAnswerWait is how long a request waits for a service to come on
// before it answers that it is still coming.
const serviceTurnAnswerWait = 20 * time.Second

// serviceTurnUndoWait is how long the files of a service that didn't come on
// have to close.
const serviceTurnUndoWait = 10 * time.Second

const serviceTurnsStoreKey = "leafen.serviceTurns"

// The reasons a service doesn't come on, beside those its data file gives
// (datafiles.Failure's kinds).
const (
	serviceTurnFailedAccounts = "accounts"
	serviceTurnFailedStart    = "start"
	serviceTurnFailedSave     = "save"
	serviceTurnFailedStopping = "stopping"
	serviceTurnFailedSetting  = "setting"
)

// serviceTurnFailure is a service that didn't come on, and why.
type serviceTurnFailure struct {
	service, cause string
	err            error
}

func (failure *serviceTurnFailure) Error() string {
	return fmt.Sprintf("the %s service stays off (%s): %v", failure.service, failure.cause, failure.err)
}

func (failure *serviceTurnFailure) Unwrap() error { return failure.err }

// serviceTurns are a server's services being turned on now, and why the last
// try of one failed, until the next.
type serviceTurns struct {
	// turn has them turned on one after another.
	turn sync.Mutex

	mu     sync.Mutex
	coming map[string]int
	failed map[string]*serviceTurnFailure
}

func serviceTurnsOf(app core.App) *serviceTurns {
	return app.Store().GetOrSet(serviceTurnsStoreKey, func() any {
		return &serviceTurns{coming: map[string]int{}, failed: map[string]*serviceTurnFailure{}}
	}).(*serviceTurns)
}

// standing says whether a service is being turned on, and why its last try
// failed, nil for one that didn't.
func (turns *serviceTurns) standing(name string) (coming bool, failed *serviceTurnFailure) {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	return turns.coming[name] > 0, turns.failed[name]
}

func (turns *serviceTurns) begins(names []string) {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	for _, name := range names {
		turns.coming[name]++
		delete(turns.failed, name)
	}
}

func (turns *serviceTurns) ends(names []string, failure *serviceTurnFailure) {
	turns.mu.Lock()
	defer turns.mu.Unlock()
	for _, name := range names {
		if turns.coming[name]--; turns.coming[name] <= 0 {
			delete(turns.coming, name)
		}
		if failure != nil && !ServiceOn(name) {
			turns.failed[name] = failure
		}
	}
}

// withNeeded are the services named and those they run on, each once, those
// needed first: the office comes on with the drive.
func withNeeded(names []string) []string {
	all := []string{}
	for _, service := range switchedServices() {
		if !slices.Contains(names, service.Name) {
			continue
		}
		if service.Needs != "" && !slices.Contains(all, service.Needs) {
			all = append(all, service.Needs)
		}
		if !slices.Contains(all, service.Name) {
			all = append(all, service.Name)
		}
	}
	return all
}

// turnOnServices turns services on for the server, with those they run on,
// behind the caller, which waits for it on what is answered: nil for those on
// now, else why not. through is the agent's connection it goes by, as the
// audit log keeps it (serverAuditThrough).
func turnOnServices(app core.App, names []string, actor, through string) <-chan *serviceTurnFailure {
	names = withNeeded(names)
	server, turns, ended := serverAppOf(app), serviceTurnsOf(app), make(chan *serviceTurnFailure, 1)
	turns.begins(names)
	began := serverBackgroundOf(app).run("services turned on", func(ctx context.Context) {
		var failure *serviceTurnFailure
		defer func() {
			// A defect in it is a failure too: it is logged, and nobody waits for good.
			if recovered := recover(); recovered != nil {
				failure = &serviceTurnFailure{service: names[0], cause: serviceTurnFailedStart,
					err: &recoveredPanic{where: "services turned on", reference: logRecoveredPanic(server, "services turned on", recovered)}}
			}
			if failure != nil {
				server.Logger().Warn("leafen: a service didn't come on; it stays off as it was", "service", failure.service, "cause", failure.cause, "error", failure.err)
			}
			turns.ends(names, failure)
			ended <- failure
		}()
		turns.turn.Lock()
		defer turns.turn.Unlock()
		failure = turnServicesOnNow(ctx, server, names, actor, through)
	})
	if !began {
		failure := &serviceTurnFailure{service: names[0], cause: serviceTurnFailedStopping, err: errors.New("the server is stopping")}
		turns.ends(names, failure)
		ended <- failure
	}
	return ended
}

// turnServicesOnNow is one turning on, the parts in their order (above).
func turnServicesOnNow(ctx context.Context, app core.App, names []string, actor, through string) *serviceTurnFailure {
	fails := func(service, cause string, err error) *serviceTurnFailure {
		if ctx.Err() != nil {
			cause = serviceTurnFailedStopping
		}
		return &serviceTurnFailure{service: service, cause: cause, err: err}
	}
	switches, err := loadServiceSwitches(app)
	if err != nil {
		return fails(names[0], serviceTurnFailedSave, err)
	}
	next := switches.turnedOn(names)
	// What comes on: one that was off only with another it needs comes back with it.
	off := offWithNeeds(next.off)
	coming := []string{}
	for _, service := range switchedServices() {
		if !ServiceOn(service.Name) && !off[service.Name] {
			coming = append(coming, service.Name)
		}
	}
	save := func() error {
		from, to := joinServiceNames(switches.off), joinServiceNames(next.off)
		if from == to {
			return nil
		}
		return app.RunInTransaction(func(txApp core.App) error {
			if err := saveServiceSwitches(txApp, next); err != nil {
				return err
			}
			return insertServerAuditDetails(txApp, actor, serverAuditServices, from, to, through)
		})
	}
	if len(coming) == 0 {
		// On already: at most a turning off that waited for the server's start is taken back.
		if err := save(); err != nil {
			return fails(names[0], serviceTurnFailedSave, err)
		}
		return nil
	}
	staysOff := func(service string) bool { return off[service] }
	if err := requireDataDiskRoom(app, datafiles.WakeKeeps(ctx, app.DataDir(), staysOff)); err != nil {
		return fails(coming[0], datafiles.FailureNoRoom, err)
	}
	waking, failed := datafiles.Wake(ctx, app.DataDir(), staysOff, func(progress datafiles.Progress) {
		app.Logger().Info("leafen: a service turned on has its data brought up", "file", progress.File, "from", progress.From, "to", progress.To, "stage", progress.Stage)
	})
	if failed != nil {
		service := coming[0]
		if slices.Contains(coming, failed.Service) {
			service = failed.Service
		}
		return fails(service, failed.Kind, errors.New(failed.Error))
	}
	undone := func(failure *serviceTurnFailure) *serviceTurnFailure {
		if err := waking.Undo(serviceTurnUndoWait); err != nil {
			app.Logger().Warn("leafen: the data of a service that didn't come on took long to close", "error", err)
		}
		return failure
	}
	// Its handlers, kept behind its door.
	checks, doors := accountChecks(app), map[string]http.Handler{}
	comes := func(service Service) bool { return slices.Contains(coming, service.Name) }
	for _, service := range mountedServices {
		if !comes(service) {
			continue
		}
		if err := guardedError(app, service.Name+" turned on", func() error {
			doors[service.Prefix] = makeServiceRoutes(app, checks, service)
			return nil
		}); err != nil {
			return undone(fails(service.Name, serviceTurnFailedStart, err))
		}
	}
	// What waited is told before anything opens, most of it while accounts
	// still change, and the last of it with them held a moment (serviceAccountNews).
	if failure := tellComing(ctx, app, coming); failure != nil {
		return undone(fails(failure.service, failure.cause, failure.err))
	}
	failure := func() *serviceTurnFailure {
		serviceAccountNews.Lock()
		defer serviceAccountNews.Unlock()
		if failure := tellComing(ctx, app, coming); failure != nil {
			return fails(failure.service, failure.cause, failure.err)
		}
		if err := errors.Join(ctx.Err(), save()); err != nil {
			return fails(coming[0], serviceTurnFailedSave, err)
		}
		for prefix, routes := range doors {
			keepServiceRoutes(app, prefix, routes)
		}
		setServicesOn(coming)
		return nil
	}()
	if failure != nil {
		return undone(failure)
	}
	waking.Begin()
	app.Logger().Info("leafen: services turned on", "services", strings.Join(coming, ", "))
	followServicesOn(app, coming)
	tellServerSet(app, actor)
	return nil
}

// tellComing tells the services coming on what waited for them.
func tellComing(ctx context.Context, app core.App, coming []string) *serviceTurnFailure {
	for _, service := range mountedServices {
		if !slices.Contains(coming, service.Name) {
			continue
		}
		if err := tellServiceWaits(ctx, app, service); err != nil {
			return &serviceTurnFailure{service: service.Name, cause: serviceTurnFailedAccounts, err: err}
		}
	}
	return nil
}

// followServicesOn is what follows a service's coming on: what it does as it
// first answers, and whoever shows which services there are hears of it.
func followServicesOn(app core.App, came []string) {
	tellAccountsUnplaced(app)
	language := serverLanguageCode(app)
	for _, service := range mountedServices {
		if !slices.Contains(came, service.Name) {
			continue
		}
		runGuarded(app, service.Name+" taking an app's place", func() { handServiceTakeover(app, service) })
		tellServiceServerLanguage(app, service, language)
		if service.Invitations.Arrived != nil {
			tellArrivalsKept(app, service.Name)
		}
	}
	// Its data was closed as the start checked the server's files.
	startDataDamageCheck(app, came...)
	// The open screens read which services there are again, and agents their tools.
	appsChanged()
	// What someone brings in may have waited for it.
	bringInsGoOn(app)
}

// openServicesCarriedOver opens the services a reset's fresh data has on once
// the server's settings came over into it: it began with the pages alone
// (carryOverServerReset). Nothing answers yet, so their handlers are made
// with the others', as the server begins to serve.
func openServicesCarriedOver(app core.App) error {
	off, err := wantedServicesOff(app)
	if err != nil {
		return err
	}
	waking, failed := datafiles.Wake(context.Background(), app.DataDir(), func(service string) bool { return off[service] }, func(datafiles.Progress) {})
	if failed != nil {
		return fmt.Errorf("opening %s after the reset: %s", failed.File, failed.Error)
	}
	setServicesOff(off)
	waking.Begin()
	return nil
}

// serviceStanding is how a service stands, as another service asks
// (account.Checks.ServiceStanding).
func serviceStanding(name string) account.ServiceStanding {
	switch {
	case ServiceOn(name):
		return account.ServiceIsOn
	case servicesFromEnvironment().set:
		return account.ServiceSetOff
	}
	return account.ServiceTurnsOn
}

// turnOnServiceFor turns a service on for another that needs it
// (account.Checks.TurnOnService), as the administrator who installs an app
// that keeps files does with the drive.
func turnOnServiceFor(ctx context.Context, app core.App, name, by string) error {
	switch serviceStanding(name) {
	case account.ServiceIsOn:
		return nil
	case account.ServiceSetOff:
		return account.ServiceStaysOff{Cause: serviceTurnFailedSetting, Why: serviceTitle(name) + " is off by the server's own setting (" + servicesEnvironment + ")."}
	}
	wait := time.NewTimer(serviceTurnAnswerWait)
	defer wait.Stop()
	select {
	case failure := <-turnOnServices(app, []string{name}, by, serverAuditDetails{Through: administeredThrough(ctx, app, by)}.kept()):
		if failure != nil {
			return account.ServiceStaysOff{Cause: failure.cause, Why: serviceTurnOnSaid(failure)}
		}
		return nil
	case <-wait.C:
	case <-ctx.Done():
	}
	return account.ErrServiceComing
}
