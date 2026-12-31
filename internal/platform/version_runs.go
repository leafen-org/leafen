package platform

import (
	"context"
	"strings"
	"time"

	"leafen.org/leafen/internal/approoms"
)

// What an app keeps running as another version of it is installed: the action
// it marks longRunning (live.go), an hour a run, and the loops of its rooms
// (rooms.go), as long as someone is in the room. Each run is one version's
// code to its end. Where the version brings steps of the app's data
// (storage.migrations), a column may mean something else after them, so what
// runs is told to stop and has a while to leave what it holds in memory — a
// game its score — before the steps, in the data it knows, and begins as the
// version installed once that is in. One that doesn't come back is ended
// (runStop.endUnheard). What else is under way — a job, a webhook's run, a
// press — is waited for (holdBehind), and whatever goes on all the same
// changes nothing of the data the steps made (appData.inTurn).
//
// A version without steps has the long run begin anew as well, for its code;
// a room's loop goes on as it began, as the game in play would be cut for
// nothing the data needs.
//
// What the administrator closes or opens of the app holds for what runs at once
// (run_now.go). But a run hears what it may do (can) as it begins, and goes by
// it: so what is kept running begins anew too where it was told otherwise
// (tellAnew), with those in its rooms staying where they are.

// renewWait is how long what an app keeps running has to end before the steps:
// the stop's own, and a moment for the run to be ended after it.
const renewWait = stopGrace + 2*time.Second

// renewBeforeSteps has what an app keeps running end where the version brings
// steps its data hasn't taken, before it takes them, and what people pressed
// just before the app was shut out from beginning any of it (shutOut).
func (service *Service) renewBeforeSteps(ctx context.Context, app *installed, data *appData, next Manifest) error {
	if app == nil {
		return nil
	}
	taken, err := data.taken(ctx)
	if err != nil || taken >= len(next.Storage.Migrations) {
		return err
	}
	stops := append(service.renewLoops(app.manifest.ID), service.renewLongRun(app.manifest.ID)...)
	over, stop := context.WithTimeout(ctx, renewWait)
	defer stop()
	for app.places.people.rest(over); len(stops) > 0 && over.Err() == nil; {
		if !stops[0].renews() {
			stops = stops[1:]
			continue
		}
		select {
		case <-over.Done():
		case <-time.After(20 * time.Millisecond):
		}
	}
	return ctx.Err()
}

// tellAnew has what an app keeps running begin anew where it was told it may do
// other than it may now, as the administrator opens a part of the app or closes one.
func (service *Service) tellAnew(ctx context.Context, app *installed) {
	can := service.canOf(ctx, app)
	if service.longToldOtherwise(app.manifest.ID, can) {
		service.renewLongRun(app.manifest.ID)
	}
	service.loopsMu.Lock()
	defer service.loopsMu.Unlock()
	for name, stop := range service.loops {
		if strings.HasPrefix(name, approoms.Name(app.manifest.ID, "", "")) && stop.toldOtherwise(can) {
			stop.renew()
		}
	}
}

// tellLongRuns is tellAnew for what changes by itself, or by what is set
// elsewhere — an address given, the mail server, the switch that shuts every
// way out —, for the long runs alone: a room's game in play isn't cut for those.
func (service *Service) tellLongRuns(ctx context.Context) {
	for _, app := range service.installedApps() {
		if app.manifest.LongRunning == nil || !app.runs() {
			continue
		}
		// One that couldn't be read is looked at again on the next tick.
		if can, read := service.canRead(ctx, app); read && service.longToldOtherwise(app.manifest.ID, can) {
			service.renewLongRun(app.manifest.ID)
		}
	}
}

// longToldOtherwise says an app's long run was told it may do other than it may
// now, the one under way or, while it rests, the last.
func (service *Service) longToldOtherwise(appID string, can map[string]bool) bool {
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	run := service.longs.runs[appID]
	return run != nil && run.stop != nil && run.stop.toldOtherwise(can)
}

// renewLongRun tells an app's long run to stop and the next to begin at once,
// as the version installed then, and answers what it told.
func (service *Service) renewLongRun(appID string) []*runStop {
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	run := service.longs.runs[appID]
	if run == nil {
		return nil
	}
	run.failures = 0
	if !run.running {
		// One that rests after it returned or failed waits no longer, and has its turn from
		// now: it may be the version that mends it. One that waits for a place keeps its turn.
		if now := time.Now(); now.Before(run.due) {
			run.due = now
		}
		return nil
	}
	run.stop.renew()
	return []*runStop{run.stop}
}
