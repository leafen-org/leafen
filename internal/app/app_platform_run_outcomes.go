//go:build !leafen_noapps

package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/keptroom"
)

// What came of an app's function is noted on its run and, for a call that
// waited its turn, on the call. A store busy or unavailable just then kept the
// note from being written and the function was run all the same: the run went
// on being said to run, the call was neither done nor tried again, and the
// next start of the server called the function a second time for it. A note
// the store doesn't take waits here and is written once it does, before any
// other call is made; one still waiting as the server stops waits in the data
// folder for the next start.

const (
	appOutcomeOfRun  = "run"
	appOutcomeOfCall = "call"
	// appOutcomesFile is in every copy of the data folder, as the database in
	// it lacks what it says.
	appOutcomesFile = ".leafen-app-outcomes.json"
)

var appOutcomeTables = map[string]string{appOutcomeOfRun: appRunsTable, appOutcomeOfCall: appHookEventsTable}

// appOutcome is what is to be noted on a run or a call.
type appOutcome struct {
	Of  string     `json:"of"`
	ID  string     `json:"id"`
	Set dbx.Params `json:"set"`

	// writing is held while it is written, and noted is that it was: written
	// again later it could undo what went on from it.
	writing sync.Mutex
	noted   bool
}

// appOutcomesWaiting are the notes yet to be written to one data folder's
// database, in the order they came.
type appOutcomesWaiting struct {
	mu      sync.Mutex
	waiting []*appOutcome
	// stopping has what waits kept in the data folder too, and filed is that
	// something is.
	stopping, filed bool
}

var appOutcomes sync.Map // data folder -> *appOutcomesWaiting

func appOutcomesOf(app core.App) *appOutcomesWaiting {
	outcomes, _ := appOutcomes.LoadOrStore(app.DataDir(), &appOutcomesWaiting{})
	return outcomes.(*appOutcomesWaiting)
}

// change changes what waits and, as the server stops, what the data folder
// says of it.
func (outcomes *appOutcomesWaiting) change(app core.App, change func()) {
	outcomes.mu.Lock()
	defer outcomes.mu.Unlock()
	change()
	if outcomes.stopping || outcomes.filed && len(outcomes.waiting) == 0 {
		outcomes.file(app)
	}
}

// file keeps what waits in the data folder, with mu held.
func (outcomes *appOutcomesWaiting) file(app core.App) {
	var err error
	if len(outcomes.waiting) > 0 {
		// On a full disk as well, which the server stops with.
		if outcomes.stopping {
			defer keptroom.LastWords()()
		}
		err = writeRestoreFile(app.DataDir(), appOutcomesFile, outcomes.waiting)
	} else if outcomes.filed {
		if err = os.Remove(filepath.Join(app.DataDir(), appOutcomesFile)); errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	if err != nil {
		app.Logger().Warn("leafen app outcomes weren't kept in the data folder", "waiting", len(outcomes.waiting), "error", err)
		return
	}
	outcomes.filed = len(outcomes.waiting) > 0
}

// noteAppOutcome notes what came of a run or a call, now or once the store
// takes it.
func noteAppOutcome(app core.App, of, id string, set dbx.Params) {
	outcome, outcomes := &appOutcome{Of: of, ID: id, Set: set}, appOutcomesOf(app)
	outcomes.change(app, func() { outcomes.waiting = append(outcomes.waiting, outcome) })
	// dropped error: the store's passing, which it waits out (saveAppOutcomes)
	_ = outcomes.write(app, outcome)
}

// stops is whether the server is stopping.
func (outcomes *appOutcomesWaiting) stops() bool {
	outcomes.mu.Lock()
	defer outcomes.mu.Unlock()
	return outcomes.stopping
}

// write notes one, and lets it go unless the store is only passing, or closed
// under it by a stopping server, whose next start notes it.
func (outcomes *appOutcomesWaiting) write(app core.App, outcome *appOutcome) error {
	outcome.writing.Lock()
	defer outcome.writing.Unlock()
	if outcome.noted {
		return nil
	}
	_, err := app.DB().Update(appOutcomeTables[outcome.Of], outcome.Set, dbx.HashExp{"id": outcome.ID}).Execute()
	if err != nil && (storePassing(err) || outcomes.stops()) {
		return err
	}
	if err != nil {
		app.Logger().Warn("leafen app outcome wasn't noted", "of", outcome.Of, "id", outcome.ID, "error", err)
	}
	outcome.noted = true
	outcomes.change(app, func() {
		outcomes.waiting = slices.DeleteFunc(outcomes.waiting, func(waits *appOutcome) bool { return waits == outcome })
	})
	return nil
}

// saveAppOutcomes writes what waits, until the store doesn't take one.
func saveAppOutcomes(app core.App) error {
	outcomes := appOutcomesOf(app)
	outcomes.mu.Lock()
	waiting := slices.Clone(outcomes.waiting)
	outcomes.mu.Unlock()
	for _, outcome := range waiting {
		if err := outcomes.write(app, outcome); err != nil {
			return err
		}
	}
	return nil
}

// fileAppOutcomesAtStop keeps what waits in the data folder as the server
// stops, what is being written then too: the server ends with its time, and a
// busy store may take longer.
func fileAppOutcomesAtStop(app core.App, background *appPlatformBackground) {
	outcomes := appOutcomesOf(app)
	outcomes.change(app, func() { outcomes.stopping = false })
	background.run(func(ctx context.Context) {
		<-ctx.Done()
		outcomes.change(app, func() { outcomes.stopping = true })
	})
}

// takeFiledAppOutcomes has what the last stop left in the data folder wait to
// be noted.
func takeFiledAppOutcomes(app core.App) {
	outcomes := appOutcomesOf(app)
	outcomes.change(app, func() {
		if outcomes.filed {
			return
		}
		filed := []*appOutcome{}
		err := readRestoreFile(filepath.Join(app.DataDir(), appOutcomesFile), &filed)
		if errors.Is(err, fs.ErrNotExist) {
			return
		}
		if err != nil {
			app.Logger().Warn("leafen app outcomes kept in the data folder weren't read", "error", err)
		}
		filed = slices.DeleteFunc(filed, func(outcome *appOutcome) bool {
			return outcome == nil || appOutcomeTables[outcome.Of] == "" || outcome.ID == "" || len(outcome.Set) == 0
		})
		outcomes.waiting, outcomes.filed = append(filed, outcomes.waiting...), true
	})
}
