package platform

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/nothingdone"
)

// errAppBusy is an action that found no place among its app's calls in time.
var errAppBusy = errors.New("the app is busy")

// errOtherVersion is a run whose app took another version as the run waited for
// its place: nothing of it ran. What no one waits for at a screen is made again
// for that version at once, in its turn; a person is told that the app is busy.
var errOtherVersion = fmt.Errorf("%w: it took another version", errAppBusy)

// tooBusy says a run found no place, among its app's calls or the engine's,
// and so nothing of it ran.
func tooBusy(err error) bool {
	return errors.Is(err, errAppBusy) || errors.Is(err, appengine.ErrBusy)
}

// errAppGone is a run of an app that was removed as the run waited.
var errAppGone = errors.New("the app isn't installed any more")

// errUnread is an action whose person's permission couldn't be read.
var errUnread = errors.New("what the person let the app use couldn't be read")

// A run no one waits for at a screen — a schedule's, a webhook's, a change's,
// a later job's — waits scheduledWait for its turn in the one line of them all
// (later_line.go), which gives as many places as the engine has children but
// one: unattendedAtOnce, or fewer on a server planned for less memory
// (memory.go).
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
	// found is its app as it was last found to stand while it goes, which each
	// thing it asks goes by (run_now.go), and let what its person let the app do
	// as it began.
	found *foundApp
	let   account.AppAccess
	// by is what set it going (started_by.go), and guest who did where it is a guest.
	by    string
	guest *toldGuest
	// as is whose run it is where another run set it going, "" where it is
	// its own to say (who_runs.go), and reaches the relay's addresses a
	// guest's may call.
	as      runKind
	reaches []string
	told    map[string]any
	made    *http.Request
	asks    *asksOfRun
	// line is what set it going where no one with an account waits for it at a
	// screen (later_line.go), and placed says its caller took its place already.
	line   lineKind
	placed bool
	// later is the line it runs of what the app does later (later_runs.go).
	later *laterRow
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
	// called marks a run another app called (app_calls.go), and guests one a
	// guest who came by a link set going, or may have: neither calls another app.
	called *calledBy
	guests bool
	// sealed is a run that has its app's own data and files alone (sealed_runs.go).
	sealed bool
	// stands says, once the run has its places, that whom it is for still lets
	// it, where that may have changed as it waited; nil where nothing else lets it.
	stands func(ctx context.Context, app *installed) error
}

// unattended says no one waits for the run at a screen.
func (run performance) unattended() bool { return run.line.behind() }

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
// version before, and is to be made again (errOtherVersion).
func (service *Service) ready(run performance) func(context.Context) error {
	return func(ctx context.Context) error {
		now, err := service.asItStands(run.app)
		switch {
		case err != nil:
			return err
		case now.digest != run.app.digest:
			return errOtherVersion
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
	engine, reads := service.config.Engine, app.manifest.actionReads(run.action)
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
	} else if !run.placed {
		wait := run.wait
		switch {
		case wait > 0:
		case run.made != nil, run.called != nil:
			wait = appCallWait
		default:
			wait = scheduledWait
		}
		if !run.unattended() {
			left, err := app.places.people.enter(ctx, reads, wait)
			if err != nil {
				return nil, err
			}
			defer left()
			// As it is once it is counted: another version may have been put in just then.
			if run.app, err = service.asItStands(app); err != nil {
				return nil, err
			}
			reads = run.app.manifest.actionReads(run.action)
		}
		leave, err := service.takePlace(ctx, engine, run.app, run, reads, wait)
		if err != nil {
			return nil, err
		}
		defer leave()
	}
	run.found = &foundApp{}
	// now is on the person's clock, the server's for the app's own run: the
	// worker has no clock of theirs.
	clock := time.Local
	if run.person.UserID != "" {
		clock = service.clock(ctx, run.person.UserID)
	}
	// anew says its person is to be asked again what they let the app do (out_consent.go).
	anew := false
	can := service.canFor(ctx, run.app, run.person.UserID)
	if run.sealed {
		can = sealedCan(can)
	}
	if run.long != nil {
		run.long.tells(can)
	}
	told := map[string]any{"action": run.action, "now": appNow().In(clock).Format(time.RFC3339), "by": run.by, "can": can}
	if run.guest != nil {
		told["guest"] = run.guest
	}
	if stands := service.longRunState(run.app); stands != "" && run.by != byLongRunning {
		told["longRun"] = stands
	}
	for name, value := range run.told {
		told[name] = value
	}
	if run.person.UserID != "" {
		person := map[string]any{"id": run.person.UserID, "name": run.person.Name}
		if run.sealed && reads {
			// What it gives goes to people elsewhere: no one's name is told it.
			person["name"] = ""
		}
		if manages, said := service.toldManages(ctx, run); said {
			person["manages"] = manages
		}
		told["person"] = person
		// The person's language, for the words the run writes them; a guest's is their screen's.
		if _, given := told["language"]; !given && !strings.HasPrefix(run.person.UserID, "guest:") {
			told["language"] = service.language(ctx, run.person.UserID)
		}
	}
	if run.person.UserID != "" && !run.sealed {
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
		if !run.app.manifest.Uses.IsZero() {
			held, outgrown, err := service.letNow(ctx, run.app, run.person.UserID)
			if err != nil {
				return nil, errUnread
			}
			told["allowed"], run.let, anew = held, held, outgrown && len(service.asked(ctx, run.app.manifest)) > 0
		}
	}
	input, err := json.Marshal(told)
	if err != nil {
		return nil, err
	}
	if run.asks == nil {
		run.asks = &asksOfRun{}
	}
	asks := run.asks
	if anew {
		asks.askAnew()
	}
	ctx = ofSteps(ctx, len(run.app.whole.Storage.Migrations))
	hosts, done := service.hostsOf(ctx, run, reads)
	defer done()
	call := service.workerOf(ctx, run, hosts)
	call.Function, call.Input, call.Reads, call.Ready, call.Unhurried = run.action, input, reads, service.ready(run), run.unattended()
	call.Timeout = time.Duration(run.app.manifest.TimeoutSeconds) * time.Second
	if run.later != nil {
		call.Timeout = laterRunLimit
	}
	if run.called != nil {
		call.Called, call.Until = true, run.called.until
	}
	if run.long != nil {
		call.Long, call.Timeout, call.MaxHostCalls = true, appengine.MaxLongCall, longRunHostCalls
	}
	// What an app's code does from here a refusal doesn't take back.
	nothingdone.Did(ctx)
	output, err := service.tried(run, &call, func() ([]byte, error) { return engine.Run(ctx, call) })
	// What an action that failed asked for isn't asked.
	if err != nil {
		service.dropRun(context.WithoutCancel(ctx), asks.all())
	}
	return output, err
}

// hostsOf are the host functions of a run, by the same names whichever it is,
// and what ends what they hold.
func (service *Service) hostsOf(ctx context.Context, run performance, reads bool) (hosts map[string]appengine.HostFunc, done func()) {
	runSQL, caller := run.app.data.run, run.person
	if reads {
		runSQL, caller.Grade = run.app.data.runReading, account.GradeRead
	}
	filler, by := service.credentials(run), actor(run.app, service.language(ctx, caller.UserID))
	sockets, socketHosts := service.sockets(ctx, run, filler, reads)
	made := map[string]hostMaker{
		"leafen_sql": func(run performance) appengine.HostFunc {
			return func(ctx context.Context, payload []byte) ([]byte, error) {
				return runSQL(ctx, payload, func(ctx context.Context, statements []appStatement) error {
					return service.laterStatements(ctx, run, caller, statements, reads)
				})
			}
		},
		"leafen_call": func(run performance) appengine.HostFunc { return service.caller(run, by, caller, reads) },
		"leafen_notify": func(run performance) appengine.HostFunc {
			if !reads {
				return service.notifier(run.app, run.person)
			}
			return func(context.Context, []byte) ([]byte, error) {
				return nil, saysNo(reasonChanges, "the manifest says this action only reads (reads): it sends no notice")
			}
		},
		"leafen_relay": func(run performance) appengine.HostFunc { return service.relayer(run, filler, reads) },
		"leafen_kv":    func(run performance) appengine.HostFunc { return service.kv(run.app, run.person, reads) },
	}
	maps.Copy(made, socketHosts)
	maps.Copy(made, service.openedHosts(run, caller, reads))
	hosts = service.madeNow(run, made)
	maps.Copy(hosts, map[string]appengine.HostFunc{
		"leafen_wait": wait(run.long),
		// A worker that keeps a room's loop is one module with its other
		// actions: those reach no room, and the loop's own replace these.
		"leafen_room_next":    outsideRoom,
		"leafen_room_send":    outsideRoom,
		"leafen_room_listing": noRoom,
		"leafen_body_read":    noBody,
	})
	maps.Copy(hosts, run.hosts)
	return guardedHosts(run.sealedTo(service.knows(run, caller, hosts))), sockets.CloseAll
}

// workerOf is the call of a run's worker with these host functions, whatever
// it is called for: the package's digest names the worker, whose bytes are
// read only for a child that hasn't got it.
func (service *Service) workerOf(ctx context.Context, run performance, hosts map[string]appengine.HostFunc) appengine.Call {
	manifest := run.app.manifest
	worker := func() ([]byte, error) {
		wasm, found, err := service.file(ctx, manifest.Slug, manifest.Worker)
		if err == nil && !found {
			err = errors.New("the package has no such file")
		}
		return wasm, err
	}
	return appengine.Call{Owner: manifest.Slug, Module: run.app.digest + ":" + manifest.Worker, Open: worker, Hosts: hosts, Unknown: guardedUnknown,
		MemoryPages: uint32(service.runMemory(manifest, run.loop)) * 16,
		CompiledIn:  compiled.In(datafiles.Scratch(service.folder, ""), manifest.Slug, run.app.digest)}
}
