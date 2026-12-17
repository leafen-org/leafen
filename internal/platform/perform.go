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

// errUnread is an action whose person's permission couldn't be read.
var errUnread = errors.New("what the person let the app use couldn't be read")

// scheduledWait is how long a scheduled run waits for a place.
const scheduledWait = 5 * time.Minute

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
	// long is a long run's stop signal (live.go): it runs in the engine for
	// long runs, up to an hour, holding none of the app's places for calls.
	long chan struct{}
	// hosts are host functions this run has besides every run's (a room's loop's).
	hosts map[string]appengine.HostFunc
}

// perform runs an action in the engine, as its person: its host functions
// are the app's own data (leafen_sql), the server's services as the person
// let the app use them (leafen_call) and notices (leafen_notify). It waits
// for a place among the app's own calls first.
func (service *Service) perform(ctx context.Context, run performance) ([]byte, error) {
	if service.config.Engine == nil {
		return nil, errors.New("the platform has no engine")
	}
	if !run.app.runs() {
		return nil, appPaused{app: run.app}
	}
	engine := service.config.Engine
	if run.long != nil {
		if engine = service.config.LongEngine; engine == nil {
			return nil, errors.New("the platform has no engine for long runs")
		}
	} else {
		wait := scheduledWait
		if run.made != nil {
			wait = appCallWait
		}
		if err := engine.Take(ctx, run.app.running, wait); err != nil {
			return nil, errAppBusy
		}
		defer func() { <-run.app.running }()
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
		Function: run.action, Input: input, Hosts: guardedHosts(hosts), Timeout: time.Duration(manifest.TimeoutSeconds) * time.Second}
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
