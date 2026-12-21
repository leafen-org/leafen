package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// errAppBusy is an action that found no place among its app's calls in time.
var errAppBusy = errors.New("the app is busy")

// tooBusy says a run found no place, among its app's calls or the engine's,
// and so nothing of it ran.
func tooBusy(err error) bool {
	return errors.Is(err, errAppBusy) || errors.Is(err, appengine.ErrBusy)
}

// errAppGone is a run of an app that was removed as the run waited.
var errAppGone = errors.New("the app isn't installed any more")

// errUnread is an action whose person's permission couldn't be read.
var errUnread = errors.New("what the person let the app use couldn't be read")

// A run no one waits for at a screen — a schedule's, a webhook's, a change's
// — waits scheduledWait for a place among its app's calls, and then for one of
// unattendedAtOnce that all such runs on the server share: one fewer than the
// engine has children (internal/platformmount; fewer on a server planned for
// less memory, memory.go), so the last is people's. As
// the app's place comes first, one whose places are all taken waits holding
// none of those; and as an app has two (maxAppCalls), no app takes them all.
const (
	scheduledWait    = 5 * time.Minute
	unattendedAtOnce = 3
)

// performance is one run of an app's action: for whom (no one for an app's
// own schedule), what its worker is told besides, and the request it
// answers, nil for a schedule's.
type performance struct {
	app    *installed
	person account.Identity
	action string
	told   map[string]any
	made   *http.Request
	asks   *asksOfRun
	// wait is how long it waits for a place among the app's calls: without
	// it appCallWait for a request, scheduledWait for the rest.
	wait time.Duration
	// long is a long run's stop (live.go): it runs in the engine for long
	// runs, up to an hour, holding none of the app's places for calls.
	long *runStop
	// loop is a long run that is a room's loop (rooms.go): it runs in the
	// engine for loops, which has a child for each loop the rooms hold.
	loop bool
	// hosts are host functions this run has besides every run's (a room's loop's).
	hosts map[string]appengine.HostFunc
	// stands says, once the run has its places, that whom it is for still lets
	// it, where that may have changed as it waited; nil where nothing else lets it.
	stands func(ctx context.Context, app *installed) error
}

// asItStands is an app as it is now, for a run that holds it as it was when
// the run was made: gone, stopped, or in the version installed since.
func (service *Service) asItStands(app *installed) (*installed, error) {
	now, held := service.app(app.manifest.Slug)
	switch {
	case !held || now.manifest.ID != app.manifest.ID:
		return nil, errAppGone
	case !now.runs():
		return nil, appPaused{app: now}
	}
	return now, nil
}

// ready says whether a run that has its places still goes: it may have waited
// minutes for them, its app removed or stopped meanwhile, or what let the run
// taken back. One whose app took another version meanwhile was made for the
// version before: it is answered as busy, to be made again.
func (service *Service) ready(run performance) func(context.Context) error {
	return func(ctx context.Context) error {
		now, err := service.asItStands(run.app)
		switch {
		case err != nil:
			return err
		case now.digest != run.app.digest:
			return errAppBusy
		case run.stands != nil:
			return run.stands(ctx, now)
		}
		return nil
	}
}

// perform runs an action in the engine, as its person: its host functions
// are the app's own data (leafen_sql), the server's services as the person
// let the app use them (leafen_call) and notices (leafen_notify). It waits
// for a place among the app's own calls first, and runs only if it still may
// once it has one (ready).
func (service *Service) perform(ctx context.Context, run performance) ([]byte, error) {
	if service.config.Engine == nil {
		return nil, errors.New("the platform has no engine")
	}
	app, err := service.asItStands(run.app)
	if err != nil {
		return nil, err
	}
	run.app = app
	engine := service.config.Engine
	if run.long != nil {
		if engine = service.config.LongEngine; run.loop {
			engine = service.config.LoopEngine
		}
		if engine == nil {
			return nil, errors.New("the platform has no engine for long runs")
		}
		// The server's stop beginning tells it to stop as well; told and not
		// back in a while, it is ended (stop.go), and as the server's file
		// closes in any case.
		opening, _ := ctx.(interface{ Stopping() <-chan struct{} })
		var end context.CancelFunc
		ctx, end = context.WithCancel(ctx)
		defer end()
		go run.long.endUnheard(ctx, end)
		if opening != nil {
			go func() {
				select {
				case <-opening.Stopping():
					run.long.tell()
				case <-ctx.Done():
				}
			}()
		}
	} else {
		wait, unattended := run.wait, run.wait == 0 && run.made == nil
		switch {
		case wait > 0:
		case run.made != nil:
			wait = appCallWait
		default:
			wait = scheduledWait
		}
		if err := engine.Take(ctx, run.app.running, wait); err != nil {
			return nil, errAppBusy
		}
		defer func() { <-run.app.running }()
		if unattended {
			places := *service.unattended.Load()
			select {
			case places <- struct{}{}:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			defer func() { <-places }()
		}
	}
	// now is on the person's clock, the server's for the app's own run: the
	// worker has no clock of theirs.
	clock := time.Local
	if run.person.UserID != "" {
		clock = service.clock(ctx, run.person.UserID)
	}
	told := map[string]any{"action": run.action, "now": time.Now().In(clock).Format(time.RFC3339)}
	for name, value := range run.told {
		told[name] = value
	}
	if run.person.UserID != "" {
		told["person"] = map[string]string{"id": run.person.UserID, "name": run.person.Name}
		// The person's language, for the words the run writes them; a guest's is their screen's.
		if _, given := told["language"]; !given && !strings.HasPrefix(run.person.UserID, "guest:") {
			told["language"] = service.language(ctx, run.person.UserID)
		}
		workspaces, err := service.workspaces(ctx, run.app, run.person.UserID)
		if err != nil {
			return nil, errUnread
		}
		if workspaces != nil {
			told["workspaces"] = workspaces
		}
		// Where the app has a place for the person, for its calls as itself (tables.go).
		if run.app.manifest.keepsPlaces() && !strings.HasPrefix(run.person.UserID, "guest:") {
			organizations, err := service.organizationsOf(ctx, run.app, run.person.UserID)
			if err != nil {
				return nil, errUnread
			}
			listed := []map[string]string{}
			for _, organization := range organizations {
				listed = append(listed, map[string]string{"id": organization.ID, "name": organization.Name})
			}
			told["organizations"] = listed
		}
		// Without it an app can't tell someone who hasn't let it read their
		// pages from someone with no workspace it may read.
		if len(run.app.manifest.Uses) > 0 {
			held, err := service.allowed(ctx, run.app, run.person.UserID)
			if err != nil {
				return nil, errUnread
			}
			told["allowed"] = held
		}
	}
	input, err := json.Marshal(told)
	if err != nil {
		return nil, err
	}
	asks := run.asks
	if asks == nil {
		asks = &asksOfRun{}
	}
	manifest := run.app.manifest
	// The package's digest names the worker, whose bytes are read only for a child that hasn't got it.
	worker := func() ([]byte, error) {
		wasm, found, err := service.file(ctx, manifest.Slug, manifest.Worker)
		if err == nil && !found {
			err = errors.New("the package has no such file")
		}
		return wasm, err
	}
	sql, caller, notify := run.app.data.run, run.person, service.notifier(run.app, run.person)
	reads := manifest.actionReads(run.action)
	if reads {
		sql, caller.Grade = run.app.data.runReading, account.GradeRead
		notify = func(context.Context, []byte) ([]byte, error) {
			return nil, errors.New("the manifest says this action only reads (reads): it sends no notice")
		}
	}
	filler := service.credentials(run.app, run.person)
	sockets, socketHosts := service.sockets(ctx, run.app, run.person, filler, reads)
	defer sockets.CloseAll()
	hosts := map[string]appengine.HostFunc{
		"leafen_sql":    sql,
		"leafen_call":   service.caller(ctx, run.app, caller, run.made, asks, reads),
		"leafen_notify": notify,
		"leafen_people": service.standing(run.app),
		"leafen_relay":  service.relayer(run.app, run.person, filler, reads),
		"leafen_kv":     service.kv(run.app, run.person, reads),
		"leafen_wait":   wait(run.long),
		// A worker that keeps a room's loop is one module with its other
		// actions: those reach no room, and the loop's own replace these.
		"leafen_room_next": outsideRoom,
		"leafen_room_send": outsideRoom,
		"leafen_body_read": noBody,
	}
	for name, host := range socketHosts {
		hosts[name] = host
	}
	for name, host := range run.hosts {
		hosts[name] = host
	}
	call := appengine.Call{Module: run.app.digest + ":" + manifest.Worker, Open: worker,
		Function: run.action, Input: input, Hosts: guardedHosts(hosts), Timeout: time.Duration(manifest.TimeoutSeconds) * time.Second,
		Ready: service.ready(run)}
	if run.long != nil {
		call.Long, call.Timeout, call.MaxHostCalls = true, appengine.MaxLongCall, longRunHostCalls
	}
	output, err := engine.Run(ctx, call)
	// What an action that failed asked for isn't asked.
	if err != nil {
		service.dropRun(context.WithoutCancel(ctx), asks.all())
	}
	return output, err
}
