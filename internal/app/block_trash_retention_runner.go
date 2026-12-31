package app

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/keptroom"
)

const (
	recoverableBlockTrashRetentionRunnerStoreKey = "leafenRecoverableBlockTrashRetentionRunner"
	recoverableBlockTrashRetentionFailureDelay   = 100 * time.Millisecond
)

type recoverableBlockTrashRetentionRunner struct {
	app   core.App
	clock durableJobClock
	wake  chan struct{}
	// rooms sends collaborators of a workspace away before a page there is
	// deleted for good, as a person's permanent deletion does.
	rooms workspaceRoomInvalidator

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	runMu  sync.Mutex
}

func newRecoverableBlockTrashRetentionRunner(app core.App) *recoverableBlockTrashRetentionRunner {
	return &recoverableBlockTrashRetentionRunner{
		app: app, clock: realDurableJobClock{}, wake: make(chan struct{}, 1),
	}
}

func (runner *recoverableBlockTrashRetentionRunner) bindRoomInvalidator(rooms workspaceRoomInvalidator) {
	runner.rooms = rooms
}

func (runner *recoverableBlockTrashRetentionRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	runner.done = make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "block trash retention runner", runner.done, runner.run)
}

func (runner *recoverableBlockTrashRetentionRunner) Shutdown(ctx context.Context) error {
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
		return fmt.Errorf("recoverable block trash retention shutdown: %w", ctx.Err())
	}
}

func (runner *recoverableBlockTrashRetentionRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

func (runner *recoverableBlockTrashRetentionRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		wait, err := keptroom.Deleting(func() (time.Duration, error) { return runner.runTurn(ctx) })
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "block-trash.retention", err)
			wait = recoverableBlockTrashRetentionFailureDelay
			// A store busy or unavailable left what was due due; the turn
			// comes back after the busy store's wait (runner_turn_wait.go).
			if storePassing(err) {
				wait = runnerTurnBusyDelay
			}
		}
		if wait == 0 {
			continue
		}
		var timerOwner durableJobTimer
		var timer <-chan time.Time
		if wait > 0 {
			timerOwner = runner.clock.newTimer(wait)
			timer = timerOwner.channelValue()
		}
		select {
		case <-ctx.Done():
			if timerOwner != nil {
				timerOwner.stop()
			}
			return
		case <-runner.wake:
		case <-timer:
		}
		if timerOwner != nil {
			timerOwner.stop()
		}
	}
}

func (runner *recoverableBlockTrashRetentionRunner) runTurn(ctx context.Context) (time.Duration, error) {
	runner.runMu.Lock()
	defer runner.runMu.Unlock()
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	// Sources kept in the trash where they stand whose time is over go
	// first, into the trash's forms this turn then ends
	// (database_source_trash_in_place_retention.go).
	inPlaceLeft, inPlaceDue, err := retireDatabaseSourcesTrashedInPlace(ctx, runner.app, runner.rooms, runner.clock.now())
	if err != nil {
		return -1, err
	}
	now := runner.clock.now().UTC().UnixMilli()
	// Each kind's items go in transactions of their own, one that fails
	// resting alone (block_trash_purge.go).
	deleted, err := purgeExpiredRecoverableBlockTrashSlice(runner.app, now)
	if err != nil {
		return -1, err
	}
	rowTrashDeleted, err := deleteExpiredDatabaseRowTrashSlice(runner.app, now)
	if err != nil {
		return -1, err
	}
	templateTrashDeleted, err := holdExpiredDatabaseTemplateTrashSlice(runner.app, now)
	if err != nil {
		return -1, err
	}
	heldCommentsPurged, err := purgeHeldCommentsSlice(runner.app, now)
	if err != nil {
		return -1, err
	}
	heldCommentsDue, err := heldCommentsNextDue(runner.app)
	if err != nil {
		return -1, err
	}
	rowPageContentLeft, err := cleanRowPageContentSlice(runner.app)
	if err != nil {
		return -1, err
	}
	nextDue, err := trashRetentionNextDue(ctx, runner.app)
	if err != nil {
		return -1, err
	}
	// Pages 30 days in the trash go, one deletion at a time.
	pagesLeft, pageDue, err := retirePageTrash(runner.app, runner.rooms, runner.clock.now())
	if err != nil {
		return -1, err
	}
	for _, due := range []sql.NullInt64{pageDue, inPlaceDue, heldCommentsDue} {
		if due.Valid && (!nextDue.Valid || due.Int64 < nextDue.Int64) {
			nextDue = due
		}
	}
	if deleted == recoverableBlockTrashPurgeSize || rowTrashDeleted == databaseRowTrashPurgeSize ||
		templateTrashDeleted == databaseRowTrashPurgeSize || heldCommentsPurged == heldCommentsPurgeSize || rowPageContentLeft || pagesLeft || inPlaceLeft {
		return 0, nil
	}
	// A database page queued for cleanup by a row deletion that did not wake
	// the runner is cleared within this wait.
	wait := rowPageContentCleanupWait
	if nextDue.Valid {
		wait = min(wait, time.Duration(nextDue.Int64-now)*time.Millisecond)
	}
	if wait <= 0 {
		return 0, nil
	}
	return trashRetentionRests(runner.app).wait(wait, time.Now()), nil
}

// trashRetentionNextDue is when the next block, database row or template in
// the trash may go, the resting ones left out. What a legal hold keeps is
// looked at again within the longest wait. Each trash's next end is its first
// entry in expiry order that may go, read along its expiry index and stopped
// there, a hold judged for the entries up to it only, not every entry of the
// trash after each deletion (2026-11-18: the block trash; then the rows' and
// the templates').
func trashRetentionNextDue(ctx context.Context, app core.App) (sql.NullInt64, error) {
	due, params := sql.NullInt64{}, dbx.Params{}
	err := app.DB().NewQuery(`
		SELECT MIN([[expires_at]]) FROM (
			SELECT * FROM (
				SELECT [[tombstone]].[[expires_at]]
				FROM {{leafen_block_trash_tombstones}} AS [[tombstone]]
				WHERE NOT EXISTS (
					SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]]
					WHERE [[trash]].[[root_block_id]] = [[tombstone]].[[root_block_id]]
						AND [[trash]].[[kind]] = 'source'
				) AND NOT ` + legalHoldRetainsPageSQL("[[tombstone]].[[page_id]]", "[[tombstone]].[[workspace_id]]") +
		trashRetentionLeftOut(app, trashRetentionBlock, "[[tombstone]].[[root_block_id]]", params) + `
				ORDER BY [[tombstone]].[[expires_at]] LIMIT 1
			)
			UNION ALL
			SELECT * FROM (
				SELECT [[row_trash]].[[expires_at]] FROM {{leafen_database_row_trash}} AS [[row_trash]]
				INDEXED BY [[idx_leafen_database_row_trash_expiry]]
				WHERE [[row_trash]].[[deleting]] = 0
					AND NOT ` + databaseRowTrashHeldSQL("[[row_trash]].[[root_row_id]]") +
		trashRetentionLeftOut(app, trashRetentionRow, "[[row_trash]].[[root_row_id]]", params) + `
				ORDER BY [[row_trash]].[[expires_at]] LIMIT 1
			)
			UNION ALL
			` + databaseTemplateTrashDueSQL(trashRetentionLeftOut(app, trashRetentionTemplate, "[[state]].[[template_id]]", params)) + `
		)
	`).Bind(params).WithContext(ctx).Row(&due)
	return due, err
}

const rowPageContentCleanupWait = 15 * time.Minute

func notifyRecoverableBlockTrashRetentionAfterCommit(app core.App) {
	notify := func() {
		runner, ok := app.Store().Get(recoverableBlockTrashRetentionRunnerStoreKey).(*recoverableBlockTrashRetentionRunner)
		if ok {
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
