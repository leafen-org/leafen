package platform

import (
	"context"
	"time"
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

// renewLongRun tells an app's long run to stop and the next to begin at once,
// as the version installed then, and answers what it told.
func (service *Service) renewLongRun(appID string) []*runStop {
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	run := service.longs.runs[appID]
	if run == nil {
		return nil
	}
	// One that rests or waits after it failed begins at once too: it may be the version that mends it.
	run.failures, run.nextStart = 0, time.Time{}
	if !run.running {
		return nil
	}
	run.stop.renew()
	return []*runStop{run.stop}
}
