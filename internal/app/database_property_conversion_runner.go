package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The runner converts pending conversions one turn at a time and removes
// recovery records whose retention has passed.
type databasePropertyConversionRunner struct {
	app  core.App
	ygo  *pocketBaseYgoPersistence
	wake chan struct{}

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	// links are the properties made text whose cells are being linked
	// (linkDatabaseTextCells), a turn each in their order, between the
	// conversions' turns.
	links []databaseTextLinking
	// linkedLast says the last turn linked cells, so a conversion goes next.
	linkedLast bool
}

func newDatabasePropertyConversionRunner(app core.App, ygo *pocketBaseYgoPersistence) *databasePropertyConversionRunner {
	return &databasePropertyConversionRunner{app: app, ygo: ygo, wake: make(chan struct{}, 1)}
}

func (runner *databasePropertyConversionRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done = cancel, make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "property conversion runner", runner.done, runner.run)
}

func (runner *databasePropertyConversionRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("database property conversion shutdown: %w", ctx.Err())
	}
}

func (runner *databasePropertyConversionRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

// running says whether the runner takes turns now.
func (runner *databasePropertyConversionRunner) running() bool {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	return runner.cancel != nil
}

// queueTextLinking queues a property's cells to link.
func (runner *databasePropertyConversionRunner) queueTextLinking(linking databaseTextLinking) {
	runner.mu.Lock()
	runner.links = append(runner.links, linking)
	runner.mu.Unlock()
	runner.notify()
}

// nextTextLinking is the first queued, taken off the queue when take says
// so, with whether there was one.
func (runner *databasePropertyConversionRunner) nextTextLinking(take bool) (databaseTextLinking, bool) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if len(runner.links) == 0 {
		return databaseTextLinking{}, false
	}
	linking := runner.links[0]
	if take {
		runner.links = runner.links[1:]
	}
	return linking, true
}

func (runner *databasePropertyConversionRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	if err := guardedError(runner.app, "property rules left behind", func() error { return runner.ygo.convertRulesUntold(ctx) }); err != nil && ctx.Err() == nil {
		// The next start goes over what this one left; conversions don't wait.
		logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "database-property-rules", err)
	}
	failures := 0
	for {
		wait, err := runner.runTurn(ctx)
		if err == nil {
			failures = 0
		} else {
			if ctx.Err() != nil {
				return
			}
			logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "database-property-conversion", err)
			wait = min(databasePropertyConversionFailureDelay<<min(failures, 8), time.Minute)
			failures++
		}
		if wait == 0 {
			continue
		}
		var timer <-chan time.Time
		if wait > 0 {
			timer = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-runner.wake:
		case <-timer:
		}
	}
}

// runTurn links a turn of cells (linkTextCells) and advances a conversion
// by turns, each going on at once while the other waits.
func (runner *databasePropertyConversionRunner) runTurn(ctx context.Context) (time.Duration, error) {
	if !runner.linkedLast {
		if linking, queued := runner.nextTextLinking(true); queued {
			runner.linkedLast = true
			return 0, runner.linkTextCells(ctx, linking)
		}
	}
	runner.linkedLast = false
	wait, err := runner.convertTurn(ctx)
	if _, queued := runner.nextTextLinking(false); queued && wait != 0 {
		return 0, err
	}
	return wait, err
}

// convertTurn advances the oldest pending conversion that doesn't rest
// (runner_item_rests.go); it waits for a wake-up, the next recovery expiry or
// a rest's end when there is none.
func (runner *databasePropertyConversionRunner) convertTurn(ctx context.Context) (time.Duration, error) {
	began := time.Now()
	now := began.UTC().UnixMilli()
	rests := runnerItemRests(runner.app, "property conversions", databasePropertyConversionFailureDelay)
	if _, err := runner.app.DB().NewQuery(`DELETE FROM {{leafen_database_property_conversions}}
		WHERE [[status]]!='pending' AND [[expires_at]]<={:now}`).Bind(dbx.Params{"now": now}).Execute(); err != nil {
		return -1, err
	}
	if turned, err := runner.buttonsTurn(ctx, began); turned || err != nil {
		return 0, err
	}
	var id string
	params := dbx.Params{}
	err := rests.pick("[[id]]", params, began, func(among string) error {
		return runner.app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_property_conversions}}
			WHERE [[status]]='pending'` + among + ` ORDER BY [[created_at]],[[id]] LIMIT 1`).Bind(params).Row(&id)
	})
	if errors.Is(err, sql.ErrNoRows) {
		next := sql.NullInt64{}
		if err := runner.app.DB().NewQuery(`SELECT MIN([[expires_at]]) FROM {{leafen_database_property_conversions}}
			WHERE [[status]]!='pending'`).Row(&next); err != nil {
			return -1, err
		}
		wait := time.Duration(-1)
		if next.Valid {
			wait = max(time.Duration(next.Int64-now)*time.Millisecond, time.Second)
		}
		return conversionButtonRests(runner.app).wait(rests.wait(wait, began), began), nil
	}
	if err != nil {
		return -1, err
	}
	// Each turn is work behind people's edits, which go first.
	yieldToPeople(ctx)
	if err := guardedError(runner.app, "property conversion", func() error {
		return runner.ygo.advanceDatabasePropertyConversion(ctx, id)
	}); err != nil {
		if ctx.Err() == nil {
			rests.failed(id, err, time.Now())
		}
		return -1, err
	}
	rests.done(id)
	return 0, nil
}

func conversionButtonRests(app core.App) *itemRests {
	return runnerItemRests(app, "property conversion buttons", databasePropertyConversionFailureDelay)
}

// buttonsTurn converts the buttons that set a conversion's property, the
// oldest first and before any cell: a button pressed meanwhile is run by what
// they become (stepsAsTypesNow). Where a property changed type again since,
// its last change says what all its steps become.
func (runner *databasePropertyConversionRunner) buttonsTurn(ctx context.Context, began time.Time) (bool, error) {
	rests := conversionButtonRests(runner.app)
	next, params := struct {
		ID    string `db:"id"`
		State int    `db:"buttons"`
		Last  bool   `db:"last"`
	}{}, dbx.Params{}
	err := rests.pick("[[conversion]].[[id]]", params, began, func(among string) error {
		return runner.app.DB().NewQuery(`SELECT [[conversion]].[[id]], [[conversion]].[[buttons]],
				NOT EXISTS (SELECT 1 FROM {{leafen_database_property_conversions}} AS [[later]]
					WHERE [[later]].[[property_id]]=[[conversion]].[[property_id]]
						AND ([[later]].[[created_at]],[[later]].[[id]]) > ([[conversion]].[[created_at]],[[conversion]].[[id]])) AS [[last]]
			FROM {{leafen_database_property_conversions}} AS [[conversion]]
			WHERE [[conversion]].[[buttons]]<2` + among + ` ORDER BY [[conversion]].[[created_at]],[[conversion]].[[id]] LIMIT 1`).Bind(params).One(&next)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Whatever of its turn fails has it rest, or it is the first again and
	// keeps those behind it waiting.
	if err := guardedError(runner.app, "property conversion buttons", func() error {
		if !next.Last {
			return setConversionButtons(runner.app, next.ID, conversionButtonsDone)
		}
		conversion, err := loadDatabasePropertyConversion(runner.app, next.ID)
		if err != nil {
			return err
		}
		yieldToPeople(ctx)
		return runner.ygo.convertButtons(ctx, conversion, next.State)
	}); err != nil {
		if ctx.Err() == nil {
			rests.failed(next.ID, err, time.Now())
		}
		return false, err
	}
	rests.done(next.ID)
	return true, nil
}

func notifyDatabasePropertyConversionAfterCommit(app core.App) {
	notify := func() {
		if runner, ok := app.Store().Get(databasePropertyConversionRunnerStoreKey).(*databasePropertyConversionRunner); ok {
			runner.notify()
		}
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				notify()
			}
			return nil
		})
		return
	}
	notify()
}
