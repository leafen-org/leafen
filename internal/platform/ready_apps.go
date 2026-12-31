package platform

import (
	"context"
	"slices"
	"sync"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/datafiles"
)

// An app's worker compiles to machine code, seconds of a small server's core,
// and whoever first opened an app just installed waited for it. So it is made
// ready behind the install's answer: compiled and kept (machinecode), nothing
// of the app run. So is one turned on again, and as the server starts each app
// whose code this Leafen's runtime can't read — after an upgrade of Leafen, or
// where a backup came back, which holds no such code. They go one after
// another, in the line of what no one waits for (later_line.go). A call that
// comes meanwhile waits for the same code rather than compiling it beside
// (appengine making.go), and the app's page says meanwhile that it is being
// made ready (info).

// readying are the apps to be made ready.
type readying struct {
	mu sync.Mutex
	// of is the opening whose work the rest is: what one before it left, over
	// before its work began say, is no one's (service.openings).
	of *datafiles.Opening
	// under is the slug of the one under way, "" for none, and waiting are those after it.
	under   string
	waiting []string
	// stop ends the one under way.
	stop context.CancelFunc
}

// readyTries is how often one is tried where the engine has no place for it.
const readyTries = 5

// readySoon has an app made ready where its code isn't kept.
func (service *Service) readySoon(app *installed) {
	opening := service.openings.Now()
	if !service.readies(app) || opening.Over() {
		return
	}
	line, slug := &service.readying, app.manifest.Slug
	line.mu.Lock()
	defer line.mu.Unlock()
	if line.of != opening {
		line.of, line.under, line.waiting = opening, "", nil
	}
	if slices.Contains(line.waiting, slug) {
		return
	}
	if line.waiting = append(line.waiting, slug); line.under == "" && len(line.waiting) == 1 {
		opening.Go("making the apps ready", func() { service.makeReady(opening) })
	}
}

// readies says that an app is to be made ready: it runs, and its code isn't kept.
func (service *Service) readies(app *installed) bool {
	return service.config.Engine != nil && app.runs() && app.data != nil && app.manifest.Worker != "" &&
		!appengine.Kept(service.workerOf(context.Background(), performance{app: app}, nil))
}

// makeReady goes through the apps that wait. What the server's stop finds
// under way ends at once, and begins anew with the next start.
func (service *Service) makeReady(opening *datafiles.Opening) {
	line := &service.readying
	for {
		ctx, stop := context.WithCancel(opening)
		line.mu.Lock()
		if line.of != opening {
			line.mu.Unlock()
			stop()
			return
		}
		if line.under = ""; len(line.waiting) == 0 || opening.Over() {
			line.waiting = nil
			line.mu.Unlock()
			stop()
			return
		}
		line.under, line.waiting, line.stop = line.waiting[0], line.waiting[1:], stop
		slug := line.under
		line.mu.Unlock()
		go func() {
			select {
			case <-opening.Stopping():
				stop()
			case <-ctx.Done():
			}
		}()
		guarded("making an app ready", func() { service.makeOneReady(ctx, slug) })
		stop()
	}
}

func (service *Service) makeOneReady(ctx context.Context, slug string) {
	for range readyTries {
		app, held := service.app(slug)
		if !held || !service.readies(app) {
			return
		}
		leave, err := service.line.take(ctx, app.manifest.ID, jobRun, scheduledWait)
		if err == nil {
			run := performance{app: app, asks: &asksOfRun{}}
			hosts, done := service.hostsOf(ctx, run, false)
			err = service.config.Engine.Warm(ctx, service.workerOf(ctx, run, hosts))
			done()
			leave()
		}
		// A module that doesn't load is told to whoever calls it.
		if ctx.Err() != nil || !tooBusy(err) {
			return
		}
	}
}

// stopReadying ends the making ready of an app about to be another version, or
// none, which would wait for it otherwise.
func (service *Service) stopReadying(slug string) {
	line := &service.readying
	line.mu.Lock()
	defer line.mu.Unlock()
	line.waiting = slices.DeleteFunc(line.waiting, func(each string) bool { return each == slug })
	if line.under == slug {
		line.stop()
	}
}

// isReadied says whether an app is being made ready, or waits for it.
func (service *Service) isReadied(slug string) bool {
	line, opening := &service.readying, service.openings.Now()
	line.mu.Lock()
	defer line.mu.Unlock()
	return line.of == opening && (line.under == slug || slices.Contains(line.waiting, slug))
}
