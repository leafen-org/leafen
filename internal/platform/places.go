package platform

import (
	"context"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/appengine/machinecode"
)

// maxAppCalls is how many of one app's calls run at once, maxAppReads how
// many more that only read (the manifest's reads), and maxAppCalled how many
// more another app called (app_calls.go); another waits for a place up to
// appCallWait, then is answered that the app is busy. What no one waits for at
// a screen has a place of its own beside them (later_line.go).
const (
	maxAppCalls  = 2
	maxAppReads  = 3
	maxAppCalled = 2
	appCallWait  = 10 * time.Second
)

// appPlaces are the places of one app's runs: one busy app waits on itself,
// not on every app. A new version of the app keeps them.
type appPlaces struct {
	calls chan struct{}
	// reads are those of the runs that only read, made as the first comes:
	// one fewer than the engine has for every app's, so no app takes them
	// all, but one where it has one.
	reads chan struct{}
	sized sync.Once
	// called are those of the runs other apps called. The runs that called
	// them hold a place each as they wait, so these take none of theirs: an
	// app two others call, or that calls one that calls it, never waits on itself.
	called chan struct{}
	// people are the runs someone waits for (enter).
	people peoplesRuns
}

func newAppPlaces() *appPlaces {
	return &appPlaces{calls: make(chan struct{}, maxAppCalls), called: make(chan struct{}, maxAppCalled)}
}

// compiled is where the apps keep the machine code their workers compile to,
// by slug, until the app is removed.
var compiled = machinecode.Compiled{Folder: "platform-engine"}

// behindWait is how long what an app runs behind has to end as another version
// of it is installed.
const behindWait = 10 * time.Second

// holdBehind keeps what no one waits for in an app from beginning — its set
// times, webhooks, changes and later jobs — until release, once what runs of
// it ended or behindWait passed: another version is installed in the gap,
// however much waits. What waits goes on after it, in the version installed,
// and a person's press meanwhile is run as ever.
//
// Where that version brings steps of the app's data, what is under way has as
// long as a run of the app may take, what people pressed too: past the steps
// it changes nothing in the data any more (appData.inTurn), and what it did
// already — a mail it sent — would be done again by whoever tries it again.
func (service *Service) holdBehind(ctx context.Context, app *installed, next Manifest) (release func()) {
	release = service.line.hold(app.manifest.ID)
	wait, steps := behindWait, app.data != nil && app.data.stands.Load() < int64(len(next.Storage.Migrations))
	if steps {
		wait = max(wait, time.Duration(app.manifest.TimeoutSeconds)*time.Second) + time.Second
	}
	over, stop := context.WithTimeout(ctx, wait)
	defer stop()
	service.line.rests(over, app.manifest.ID)
	if steps {
		app.places.people.rest(over)
	}
	return release
}

// takePlace takes one of an app's places for a run, and answers how to give
// it back. A run that only reads has places of its own where the engine
// does, and takes the app's others too where it has but one of them; one no
// one waits for at a screen stands in the line for those, whatever it does.
func (service *Service) takePlace(ctx context.Context, engine *appengine.Engine, app *installed, run performance, reads bool, wait time.Duration) (func(), error) {
	if run.line != attended {
		return service.takeTurn(ctx, app, run.line, wait)
	}
	places, others := app.places.calls, (chan struct{})(nil)
	switch readers := engine.Readers(); {
	case run.called != nil:
		places = app.places.called
	case reads && readers > 0:
		app.places.sized.Do(func() { app.places.reads = make(chan struct{}, min(max(readers-1, 1), maxAppReads)) })
		if places = app.places.reads; readers <= appengine.FewReaders {
			others = app.places.calls
		}
	}
	leave, err := engine.TakeOne(ctx, places, others, wait)
	if err != nil {
		return nil, errAppBusy
	}
	return leave, nil
}

// takeTurn takes an app's place, and the server's, for a run of a kind that
// stands in the line (later_line.go).
func (service *Service) takeTurn(ctx context.Context, app *installed, kind lineKind, wait time.Duration) (func(), error) {
	return service.line.take(ctx, app.manifest.ID, kind, wait)
}
