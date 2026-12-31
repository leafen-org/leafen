package platform

import (
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appturns"
)

// Whose turn it is among the actions apps keep running (live.go). A server
// planned for little memory has places for fewer of them than it has apps that
// ask, one at fewest: the one that has waited longest begins as a place comes
// free, and one that ran its hour comes behind those that wait
// (appturns.Next). The app hears how its own stands, and the administrator
// reads which wait.

// longRun is one app's action kept running.
type longRun struct {
	stop     *runStop
	running  bool
	failures int
	// due is the moment the next may begin from, by which it has its turn; of
	// one under way it is the moment that one had it by.
	due       time.Time
	lastError string
}

type longRuns struct {
	mu   sync.Mutex
	runs map[string]*longRun
	// under are those that hold a place, with those told to stop that haven't
	// ended yet, whose app may be gone from runs.
	under map[*longRun]bool
	// opening is platform.db's opening these are of.
	opening any
}

// How an app's long run stands, as the app's other runs and the administrator hear it.
const (
	longRunning = "running"
	// longWaiting is one that might begin, had others not all the places.
	longWaiting = "waiting"
	// longResting is one that begins later by itself: a while after it
	// returned or failed, or in a moment.
	longResting = "resting"
)

// opens begins the line anew for another opening of platform.db, as the desktop
// app's restore makes one in the same program. None of the last one's runs goes
// on, and one that was to begin just as that one ended never did (Opening.Go):
// it would hold its place for good, on a server with one place from every app.
func (longs *longRuns) opens(opening any) {
	if longs.opening != opening {
		longs.opening, longs.runs, longs.under = opening, nil, nil
	}
}

// turns answers the apps whose runs begin now, of those that keep one running,
// each with whether it is shut out as another version is installed. It lets go
// of what is kept of any other, and tells its run to stop.
func (longs *longRuns) turns(shut map[string]bool, now time.Time, places int) []string {
	for id, run := range longs.runs {
		if _, wanted := shut[id]; wanted {
			continue
		}
		if run.running {
			run.stop.tell()
		}
		delete(longs.runs, id)
	}
	if longs.runs == nil {
		longs.runs = map[string]*longRun{}
	}
	for id := range shut {
		if longs.runs[id] == nil {
			longs.runs[id] = &longRun{due: now}
		}
	}
	begins := []string{}
	for _, id := range longs.next(now, places) {
		// One shut out has its place kept: it begins once its version stands.
		if !shut[id] {
			begins = append(begins, id)
		}
	}
	return begins
}

// next is whose turn it is among those that don't run.
func (longs *longRuns) next(now time.Time, places int) []string {
	due := map[string]time.Time{}
	for id, run := range longs.runs {
		if !run.running {
			due[id] = run.due
		}
	}
	return appturns.Next(due, now, places-len(longs.under))
}

// begin has an app's run take a place, until over.
func (longs *longRuns) begin(id string) (*longRun, *runStop) {
	run := longs.runs[id]
	run.running, run.stop = true, newRunStop()
	if longs.under == nil {
		longs.under = map[*longRun]bool{}
	}
	longs.under[run] = true
	return run, run.stop
}

// over keeps how an app's long run ended and from when the next may begin, and
// says whether to look at once whose turn it is; ended says that the server's
// stop ended it.
func (longs *longRuns) over(run *longRun, started, now time.Time, err error, ended bool) (look bool) {
	longs.mu.Lock()
	defer longs.mu.Unlock()
	delete(longs.under, run)
	anew := run.stop.renews()
	run.running = false
	run.stop.renewed()
	switch {
	case anew:
		// Its turn goes on as the version installed, before those that wait.
		run.failures = 0
	case tooBusy(err):
		// It found no place, and nothing of it ran: it keeps its turn, and is looked at on the next tick.
		return false
	case err != nil && !ended:
		run.failures++
		run.lastError = runFailureCode(err)
		run.due = now.Add(min(time.Duration(run.failures*run.failures)*longRunRest, longRunBackoffMax))
	case now.Sub(started) >= appengine.MaxLongCall-longRunWaitMax:
		// It ran its hour: again at once, behind those that wait.
		run.failures, run.due = 0, now
	default:
		run.failures, run.due = 0, now.Add(longRunRest)
	}
	return !ended
}

// longPlaces is how many long runs the server keeps going at once.
func (service *Service) longPlaces() int {
	if service.config.LongEngine == nil {
		return 0
	}
	return service.config.LongEngine.Children()
}

// longRunState is how the action an app keeps running stands, "" for an app
// that keeps none, or has it stopped now.
func (service *Service) longRunState(app *installed) string {
	if app.manifest.LongRunning == nil || !app.runs() || service.leaves(app) {
		return ""
	}
	service.longs.mu.Lock()
	defer service.longs.mu.Unlock()
	return service.longs.state(app.manifest.ID, time.Now(), service.longPlaces())
}

func (longs *longRuns) state(id string, now time.Time, places int) string {
	run := longs.runs[id]
	switch {
	case run == nil:
		return longResting
	case run.running:
		return longRunning
	case now.Before(run.due):
		return longResting
	}
	for _, begins := range longs.next(now, places) {
		if begins == id {
			return longResting
		}
	}
	return longWaiting
}
