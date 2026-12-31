package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	scheduledBackupRunnerStoreKey = "leafenScheduledBackupRunner"
	// How long the runner sleeps with nothing due, and how soon a run that
	// failed, or found another backup or restore going, tries again.
	scheduledBackupIdleDelay  = time.Hour
	scheduledBackupRetryDelay = time.Hour
	scheduledBackupBusyDelay  = time.Minute
)

type scheduledBackupRunner struct {
	app    core.App
	wake   chan struct{}
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	// left ends once a run given up with its folder answering nothing does
	// (scheduled_backup_place_silent.go); nil for none.
	left <-chan struct{}
}

func newScheduledBackupRunner(app core.App) *scheduledBackupRunner {
	return &scheduledBackupRunner{app: app, wake: make(chan struct{}, 1)}
}

func (runner *scheduledBackupRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done = cancel, make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "scheduled backup runner", runner.done, runner.run)
}

func (runner *scheduledBackupRunner) Shutdown(ctx context.Context) error {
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
		return fmt.Errorf("scheduled backup shutdown: %w", ctx.Err())
	}
}

func (runner *scheduledBackupRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

func notifyScheduledBackupRunner(app core.App) {
	if runner, ok := app.Store().Get(scheduledBackupRunnerStoreKey).(*scheduledBackupRunner); ok {
		runner.notify()
	}
}

func (runner *scheduledBackupRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	for {
		wait, err := runner.runTurn(ctx, time.Now())
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logRunnerTurnError(runner.app, errorCodeJobRunnerFailed, "scheduled-backup", err)
			wait = scheduledBackupRetryDelay
		}
		select {
		case <-ctx.Done():
			return
		case <-runner.wake:
		case <-time.After(wait):
		}
	}
}

// runTurn backs up when backups are on and one is due or asked for, and
// answers how long to wait before looking again. Only this runner marks a
// run going, one turn at a time, so a mark it finds is a run cut off with
// the server, or one a restored snapshot was taken during.
func (runner *scheduledBackupRunner) runTurn(ctx context.Context, now time.Time) (time.Duration, error) {
	// A server that holds its work backs nothing up (server_work_held.go): a
	// moved one's data is from before the move, and the server that took it
	// over goes on as this one in the place, its backups counted as its own;
	// a paused one can't reach the place.
	if serverWorkHeld(runner.app) {
		return serverWorkHeldLook, nil
	}
	// Read with what seals it, waiting for a key being wrapped: a run never
	// writes unsealed past one (scheduled_backup_key_wrap.go).
	toRun, err := loadScheduledBackupToRun(runner.app)
	if err != nil {
		return 0, err
	}
	schedule := toRun.schedule
	if !schedule.Enabled || !schedule.targetSet() {
		return scheduledBackupIdleDelay, nil
	}
	due := scheduledBackupDueAt(schedule, now)
	if !schedule.RunRequested && due.After(now) {
		return min(due.Sub(now), scheduledBackupIdleDelay), nil
	}
	// A backup asked for between two scheduled ones ("Back up to the backup
	// place now"), or a try again after one that failed, leaves the
	// schedule's own next time where it was: the schedule keeps its times
	// rather than moving to whenever someone pressed or a try worked
	// (scheduled_backup_next_time.go). One that fails is tried again an hour
	// on, by the schedule's own time at the latest.
	ownNext := scheduledBackupOwnTimeAfter(scheduledBackupOwnTime(schedule, now), schedule.IntervalHours, now)
	secret, err := toRun.secret, toRun.secretErr
	if errors.Is(err, errBackupProtectionRequired) {
		// Shown on the screen as the last run's failure until one exists.
		return scheduledBackupIdleDelay, runner.refuseUnsealed(now)
	}
	if err != nil {
		return 0, err
	}
	// One backup or restore at a time, with PocketBase's own as well.
	if runner.app.Store().Has(core.StoreKeyActiveBackup) {
		return scheduledBackupBusyDelay, nil
	}
	runner.app.Store().Set(core.StoreKeyActiveBackup, "leafen-scheduled-backup")
	defer runner.app.Store().Remove(core.StoreKeyActiveBackup)
	// Its progress shows from here until it ends (backup_progress.go),
	// from before the request for it is cleared: a backup asked for while
	// it runs finds it and starts nothing more.
	progress := startBackupProgress(runner.app, backupProgressStoreKey, backupProgressKindBackup, "")
	ended := false
	finish := func() administratorBackupProgress {
		ended = true
		return endBackupProgress(runner.app, backupProgressStoreKey, progress)
	}
	defer func() {
		if !ended {
			finish()
		}
	}()
	if _, err := runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[running_since]] = {:now},
		[[run_requested]] = 0 WHERE [[id]] = 'default'`).Bind(dbx.Params{"now": now.UnixMilli()}).Execute(); err != nil {
		return 0, err
	}
	outcome, runErr := runner.writeSnapshotAgain(withBackupProgress(ctx, progress), schedule, secret, now, progress)
	if ctx.Err() != nil {
		// Stopped with the server: the next start tries again.
		_, _ = runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[running_since]] = 0,
			[[run_requested]] = 1 WHERE [[id]] = 'default'`).Execute()
		return 0, ctx.Err()
	}
	finished := time.Now()
	// The run as it ended stays: where a failed one stopped, or all a
	// finished one went through and sent.
	run := finish()
	if runErr != nil {
		// Why, in the place's own words, beside its code (backup_failure_reason.go).
		code := scheduledBackupErrorCode(runErr)
		run.ErrorCode, run.ErrorReason = code, backupFailureReason(runErr, scheduledBackupSecrets(runner.app, schedule)...)
		run.ErrorCause = backupFailureCause(runErr)
		logBackupFailure(runner.app, code, "scheduled-backup", "snapshot", runErr, run.ErrorReason)
		// Tried again an hour on, by its own time at the latest (scheduledBackupDueAt).
		next := finished.Add(scheduledBackupRetryWait(schedule.IntervalHours))
		if ownNext.Before(next) {
			next = ownNext
		}
		_, err := runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[running_since]] = 0,
			[[last_finished_at]] = {:finished}, [[last_error_code]] = {:code}, [[next_run_at]] = {:next},
			[[last_run_json]] = {:run}
			WHERE [[id]] = 'default'`).Bind(dbx.Params{
			"finished": finished.UnixMilli(), "code": code, "next": ownNext.UnixMilli(), "run": scheduledBackupLastRunJSON(run),
		}).Execute()
		if err == nil {
			// Failing again and again, it tells the administrators.
			if alertErr := recordScheduledBackupRunFailure(runner.app, run, finished); alertErr != nil {
				logDurableJobDiagnostic(runner.app, code, newDiagnosticReference(), "", "scheduled-backup", "alert", alertErr)
			}
		}
		return min(next.Sub(finished), scheduledBackupIdleDelay), err
	}
	// Its own time stays, the try again after a failure going with the error.
	next := ownNext
	// What it sent counts the packed database too.
	run.Step, run.BytesSent = backupProgressStepDone, outcome.AddedBytes
	// Said once, by the run that sealed them.
	run.SnapshotsSealed = outcome.SealedEarlier
	run.KeysKeptAside = outcome.KeysKeptAside
	if outcome.WritersUnread > 0 {
		// Left as they are, which the last run shows and says why.
		run.SnapshotsUnread = outcome.WritersUnread
		run.SnapshotsUnreadReason = backupFailureReason(outcome.WritersUnreadWhy, scheduledBackupSecrets(runner.app, schedule)...)
		runner.app.Logger().Warn("scheduled backup: backups whose server couldn't be told stay as they are",
			"snapshots", run.SnapshotsUnread, "reason", run.SnapshotsUnreadReason)
	}
	_, err = runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[running_since]] = 0,
		[[last_finished_at]] = {:finished}, [[last_success_at]] = {:finished}, [[last_error_code]] = '',
		[[last_snapshot]] = {:snapshot}, [[last_snapshot_sha256]] = {:sha256}, [[last_added_bytes]] = {:added},
		[[snapshot_count]] = {:count}, [[next_run_at]] = {:next}, [[last_run_json]] = {:run}
		WHERE [[id]] = 'default'`).Bind(dbx.Params{
		"finished": finished.UnixMilli(), "snapshot": outcome.Snapshot, "sha256": outcome.ManifestSHA256,
		"added": outcome.AddedBytes, "count": outcome.Snapshots, "next": next.UnixMilli(), "run": scheduledBackupLastRunJSON(run),
	}).Execute()
	if err == nil {
		err = clearScheduledBackupFailures(runner.app)
	}
	if err == nil {
		// Beside the data, for the startup recovery screen while the
		// database won't open.
		if noteErr := writeLastBackupNote(runner.app.DataDir(), schedule, outcome, finished); noteErr != nil {
			logDurableJobDiagnostic(runner.app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
				"scheduled-backup", "last-backup-note", noteErr)
		}
	}
	if err == nil {
		// A backup after a restore holds what the restore brought back, so
		// the data from before it is no longer kept.
		if releaseErr := releaseRestoreKeepAfterBackup(runner.app); releaseErr != nil {
			logDurableJobDiagnostic(runner.app, errorCodeScheduledBackupRestoreFailed, newDiagnosticReference(), "",
				"scheduled-backup", "restore-release", releaseErr)
		}
	}
	return min(next.Sub(finished), scheduledBackupIdleDelay), err
}

// refuseUnsealed keeps a backup due for a place off this machine that has
// nothing to seal it, showing why; it goes once a recovery code or a
// password exists (the protection routes wake the runner).
func (runner *scheduledBackupRunner) refuseUnsealed(now time.Time) error {
	_, err := runner.app.DB().NewQuery(`UPDATE {{leafen_scheduled_backups}} SET [[last_finished_at]] = {:now},
		[[last_error_code]] = {:code} WHERE [[id]] = 'default' AND [[last_error_code]] != {:code}`).Bind(dbx.Params{
		"now": now.UnixMilli(), "code": errorCodeBackupProtectionRequired,
	}).Execute()
	return err
}
