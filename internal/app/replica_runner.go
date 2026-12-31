package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Continuous replication: with backups on, an
// administrator can have every change go out within seconds to the same
// place — the database through Litestream, the files and the secrets
// through the replica's file list — so another server can come back a few
// seconds behind after a disaster (replica_restore.go).
//
// Only one server writes a replica. "owner.json" beside it names the server
// that does by a mark this server keeps in its data folder, which no backup
// or replica carries. A server restored from the replica takes the mark's
// place; the server it replaced, back again, finds another named and stops
// sending and taking changes — it has moved — until an administrator keeps
// it apart as a server of its own. A server is never let write a replica
// another one holds.

const (
	replicationRunnerStoreKey = "leafenReplicationRunner"
	replicationEnv            = "LEAFEN_BACKUP_REPLICATION"
	replicaHolderName         = ".leafen-replica-holder"
	replicaFencedName         = ".leafen-replica-moved"
	replicaOwnerName          = "owner.json"
	// The runner's turn comes this often: the database goes out as often by
	// itself, and the files at their own pace (replica_files_look.go).
	replicaTurnEvery = time.Second
	// How long an owner read stays good for the writes after it, and how
	// long a server that takes a replica over waits before writing, so the
	// one it replaced has read the new owner.
	replicaOwnerCheckEvery = 5 * time.Second
	replicaTakeOverWait    = 15 * time.Second
	// A fresh claim is read back after this long, so of two servers
	// claiming an empty place at once only the one holding it goes on.
	replicaClaimSettle = 2 * time.Second
	// How often a running replica checks its place still restores to what
	// was sent (replicationSession.verifyPlace).
	replicaVerifyEvery = time.Minute
	// How long what waits may fail to go before administrators hear
	// (replicationStatus.TroubleSince).
	replicaFailingAfter = time.Minute
	replicaRetryDelay   = 30 * time.Second
	replicaIdleDelay    = time.Hour
)

var (
	errReplicaOwnedElsewhere = errors.New("another server's replica is there")
	// errReplicaMissing is a place where this server's replica was and no
	// owner is now: an empty mount point, or a replica removed. It isn't
	// taken afresh by itself, as the standby may hold the replica elsewhere;
	// turning replication off and on starts it again.
	errReplicaMissing = errors.New("the replica this server wrote isn't at its place")
)

// replicationWanted is whether the replica should be going: backups on with
// a place, and replication turned on there or by the environment.
func replicationWanted(stored storedScheduledBackup) bool {
	if !stored.Enabled || !stored.targetSet() {
		return false
	}
	if set, on := replicationFromEnvironment(); set {
		return on
	}
	return stored.ReplicationEnabled
}

// replicationFromEnvironment reads LEAFEN_BACKUP_REPLICATION: whether it is
// set, and whether it turns replication on.
func replicationFromEnvironment() (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(replicationEnv))) {
	case "on", "true", "1", "yes":
		return true, true
	case "off", "false", "0", "no":
		return true, false
	}
	return false, false
}

// replicationStatus is what the screen shows of the replica.
type replicationStatus struct {
	State string
	// LastSyncAt is the last moment everything of which is in the replica,
	// and BehindSince since when the change or file waiting longest waits,
	// zero with none.
	LastSyncAt  time.Time
	BehindSince time.Time
	ErrorCode   string
	// TroubleSince is since when what waits isn't going: a send failing, or
	// a change of the database's waiting a minute. A file or a copy of the
	// database on its way is no trouble, however long it takes.
	TroubleSince time.Time
	FailingSince time.Time
	MovedTo      string
	// Paused is a paired primary that can't raise its beat: it takes no
	// changes until it can, as its standby may take over.
	Paused bool
	// Holds is whether what the replica says it holds is there.
	Holds replicaHolds
	// Left is what a replica that starts hasn't got yet.
	Left replicaLeft
}

// replicaHolds is what the comparing of a replica with its place
// (replica_files_compare.go) says of it: whether it still goes on, how much of
// a hundred it has gone through, the files the place turned out to lack that
// go again, and those neither it nor this server has any more.
type replicaHolds struct {
	Checking               bool
	Percent, Lacking, Lost int
}

type replicationRunner struct {
	app    core.App
	wake   chan struct{}
	moved  chan errReplicaMoved
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	status replicationStatus
	// sending is the going session's files, for one just put in
	// (replica_files_came.go), nil with none going.
	sending atomic.Pointer[replicaFilesSending]
	lease   primaryLease
	started time.Time
	// paused is read by every change the server takes, and hold has those of
	// its first moments wait (replica_start_hold.go).
	paused atomic.Bool
	// handingOver is that pause as its standby takes over (serverHandingOver).
	handingOver atomic.Bool
	hold        atomic.Pointer[replicaStartHold]
	// changes are those the server is taking now (replica_handover_taken.go).
	changes changesUnderWay
	// standby is what the screen shows of a standby's following, and whether
	// it was asked to take over now.
	standby standbyStatus
	// direct is what a primary's last direct check of its standby found
	// (replica_pair_check.go); primaryServing, when a standby last answered
	// a check of its primary saying it takes changes.
	direct         string
	primaryServing time.Time
	// pausedSince is when a pause began, 0 unpaused (replica_remote_access.go).
	pausedSince atomic.Int64
	// left is the files of a takeover still to come or to send, and leaving
	// whether this server sends what it left (replica_left_behind.go).
	left        replicaServerLeft
	leaving     atomic.Bool
	leavingWait sync.WaitGroup
}

func newReplicationRunner(app core.App) *replicationRunner {
	return &replicationRunner{app: app, wake: make(chan struct{}, 1), moved: make(chan errReplicaMoved, 1),
		status: replicationStatus{State: replicationStateOff}}
}

func (runner *replicationRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel, runner.done, runner.started = cancel, make(chan struct{}), time.Now()
	runner.holdAtStart()
	go runGuardedLoop(ctx, runner.app, "replication runner", runner.done, runner.run)
}

// Shutdown stops the replica once everything else has stopped writing: the
// last changes go out first, within the shutdown's time.
func (runner *replicationRunner) Shutdown(ctx context.Context) error {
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
		return fmt.Errorf("replication shutdown: %w", ctx.Err())
	}
}

func (runner *replicationRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

func notifyReplicationRunner(app core.App) {
	if runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner); ok {
		runner.notify()
	}
}

func replicationStatusOf(app core.App) replicationStatus {
	if runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner); ok {
		runner.mu.Lock()
		defer runner.mu.Unlock()
		return runner.status
	}
	return replicationStatus{State: replicationStateOff}
}

// setStatus changes the replica's status. A state that moves (failing, going
// again) reaches the administrators' open screens at once, whose band then
// says it rather than at its next read (server_settings_follow.go).
func (runner *replicationRunner) setStatus(change func(*replicationStatus)) {
	runner.mu.Lock()
	was := runner.status.State
	change(&runner.status)
	moved := runner.status.State != was
	runner.mu.Unlock()
	if moved {
		noteServerSettingsChangedSoon(runner.app)
	}
}

func (runner *replicationRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	var session *replicationSession
	var standby *standbySession
	stop := func() {
		if session != nil {
			session.close()
			session = nil
		}
	}
	stopStandby := func() {
		if standby != nil {
			standby.close()
			standby = nil
		}
	}
	defer stop()
	defer stopStandby()
	leavingCtx, stopLeaving := context.WithCancel(ctx)
	defer func() { stopLeaving(); runner.leavingWait.Wait() }()
	retry := replicaRetryDelay
	// Whether a standby's copy may lie here, of a server that is one no more.
	followed := true
	for {
		wait, unsettled := replicaTurnEvery, false
		stored, err := loadScheduledBackup(runner.app)
		fence := readReplicaFence(runner.app.DataDir())
		runner.startLeftBehind(leavingCtx, fence)
		switch {
		// Settings the store kept from being read leave the replica as it
		// goes, neither off nor moved: the busy store's wait (failed).
		case logRunnerTurnWait(runner.app, "replica.settings", err):
			wait = runnerTurnBusyDelay
		// A moved server may follow the server that took its data over, as
		// its standby, still taking no changes of its own until it takes
		// over (an old primary goes down to standby).
		case fence != nil && (err != nil || !stored.StandbyEnabled):
			stop()
			stopStandby()
			runner.setStandby(standbyStatus{})
			runner.setStatus(func(status *replicationStatus) {
				*status = replicationStatus{State: replicationStateMoved, MovedTo: fence.MovedTo}
			})
			wait = replicaIdleDelay
		case err == nil && stored.StandbyEnabled:
			// A standby follows; it doesn't replicate data of its own.
			stop()
			followed = true
			runner.setStatus(func(status *replicationStatus) { *status = replicationStatus{State: replicationStateOff} })
			if runner.standbyStatus().TakingOver {
				wait = replicaIdleDelay
				break
			}
			if standby != nil && standby.joinedAnew(stored) {
				stopStandby()
				runner.setStandby(standbyStatus{})
			}
			if standby == nil {
				started, err := runner.beginStandby(ctx, stored)
				if errors.Is(err, errReplicaPlaceAnew) && ctx.Err() == nil {
					wait = 0
					break
				}
				if errors.Is(err, errStandbyDismissed) {
					runner.stopBeingStandby(stored)
					break
				}
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					runner.noteStandby(nil, stored, err)
					// A standby keeps watching for its primary: it tries again
					// every 30 seconds, not ever later as a failing replica
					// does (2026-10-18: after a minute's outage of the place it
					// came back to watching only minutes later).
					wait = replicaRetryDelay
					break
				}
				standby, retry, wait = started, replicaRetryDelay, 0
				break
			}
			gone, err := runner.standbyTurn(ctx, standby, stored)
			if errors.Is(err, errReplicaPlaceAnew) && ctx.Err() == nil {
				// Another session asks anew (replica_place_silent.go).
				stopStandby()
				wait = 0
				break
			}
			if errors.Is(err, errStandbyDismissed) {
				stopStandby()
				runner.stopBeingStandby(stored)
				break
			}
			runner.noteStandby(standby, stored, err)
			// What is on its way comes first (replica_standby_files.go).
			// Without what the replica lacks, or on one older than what is
			// here, it goes only as asked to (replica_standby_older.go).
			ready := false
			if err == nil {
				ready, err = runner.readyToTakeOver(ctx, standby, gone && stored.StandbyAutoTakeover)
			}
			asked := ready && err == nil && runner.takeoverAsked()
			// A primary that still answers directly that it takes changes,
			// or asked lately saying so, isn't taken over by itself
			// (replica_pair_check.go).
			if err == nil && ready && gone && !asked && !standby.owned && stored.StandbyAutoTakeover &&
				(runner.primaryServingHeard(time.Now()) || standby.askPrimary(ctx, stored.StandbyPrimaryOrigin)) {
				gone = false
				runner.noteStandby(standby, stored, nil)
			}
			if err == nil && ready && (asked || standby.owned || (gone && stored.StandbyAutoTakeover)) {
				// A defect in it is its failure: left marked as taking over,
				// this server neither followed nor took over again.
				runner.markTakingOver(true)
				if err := guardedError(runner.app, "standby takeover", func() error { return runner.takeOver(ctx, standby, stored) }); err != nil {
					runner.markTakingOver(false)
					if errors.Is(err, errStandbyDismissed) {
						stopStandby()
						runner.stopBeingStandby(stored)
						break
					}
					runner.noteStandby(standby, stored, err)
					stopStandby()
					break
				}
				closeScheduledBackupStore(standby.store)
				standby.end()
				standby = nil
			} else if err != nil {
				// Following that stopped starts again.
				stopStandby()
			}
		case err == nil && session == nil && runner.hasLeftStandby(stored):
			stopStandby()
			runner.setStandby(standbyStatus{})
			runner.setStatus(func(status *replicationStatus) { *status = replicationStatus{State: replicationStateOff} })
			if wait = 0; !runner.settleLeftStandby(ctx, stored) {
				unsettled, wait = true, replicaRetryDelay
			}
		case err != nil || !replicationWanted(stored):
			stop()
			stopStandby()
			runner.setStandby(standbyStatus{})
			runner.setStatus(func(status *replicationStatus) { *status = replicationStatus{State: replicationStateOff} })
			if wait = replicaIdleDelay; err == nil && runner.hasLeftStandby(stored) {
				wait = 0
			}
		case session != nil && session.destination != replicaDestination(runner.app, stored):
			stop()
			wait = 0
		case session == nil:
			runner.setStatus(func(status *replicationStatus) {
				if status.State != replicationStateFailing {
					status.State = replicationStateStarting
				}
			})
			started, err := runner.start(ctx, stored)
			var moved errReplicaMoved
			switch {
			case errors.As(err, &moved):
				runner.becomeMoved(moved, false)
				wait = 0
			case errors.Is(err, errReplicaPlaceAnew) && ctx.Err() == nil:
				wait = 0
			case err != nil:
				if ctx.Err() != nil {
					return
				}
				// One the store only kept waiting comes again after its wait.
				if wait = runnerTurnBusyDelay; runner.failed(err) {
					wait, retry = retry, min(retry*2, 5*time.Minute)
				}
			default:
				session, retry = started, replicaRetryDelay
				wait = 0
				// Its files wait from now on, not only from its first turn.
				runner.observe(session, nil)
			}
		default:
			err := runner.turn(ctx, session, stored)
			var moved errReplicaMoved
			switch {
			case errors.As(err, &moved):
				handed := session.handedOver
				stop()
				runner.becomeMoved(moved, handed)
				wait = 0
			case errors.Is(err, errReplicaPlaceAnew):
				// Another session asks anew (replica_place_silent.go).
				stop()
				wait = 0
			default:
				runner.observe(session, err)
			}
		}
		if followed && err == nil && !stored.StandbyEnabled && standby == nil {
			followed = false
			dropLeftStandbyFolder(runner.app)
		}
		// A session read it as it began (startSession); none asks where nothing is sent.
		if fence != nil || (err == nil && (stored.StandbyEnabled || (!replicationWanted(stored) && !unsettled && !runner.hasLeftStandby(stored)))) {
			runner.ownerKnown()
			releaseReplicaLog(runner.app, false)
		}
		// One that will pause unless its place answers looks at itself sooner than it tries again.
		pausing, next := runner.notePauseAt(session, unsettled), time.Now().Add(wait)
		for waiting := true; waiting; {
			look := time.Until(next)
			if pausing {
				look = min(look, replicaBeatEvery)
			}
			select {
			case <-ctx.Done():
				return
			case moved := <-runner.moved:
				handed := session != nil && session.handedOver
				stop()
				runner.becomeMoved(moved, handed)
				waiting = false
			case <-runner.wake:
				waiting = false
			case <-time.After(look):
				if waiting = pausing && time.Now().Before(next); waiting {
					pausing = runner.notePauseAt(session, unsettled)
				}
			}
		}
	}
}

// notePause keeps whether a paired primary must pause: from its session's
// beat, or, with no session going, from how long since its last beat.
func (runner *replicationRunner) notePause(session *replicationSession) {
	runner.notePauseAt(session, false)
}

// notePauseAt is notePause for one that has a standby left to tell (left), its
// replication off (replica_standby_released.go). It answers whether a primary
// with no session doesn't pause yet, and will.
func (runner *replicationRunner) notePauseAt(session *replicationSession, left bool) (pausing bool) {
	paused := false
	if session != nil {
		paused = session.paused()
	} else if holder, err := loadReplicaHolder(runner.app.DataDir()); err == nil {
		stored, loadErr := loadScheduledBackup(runner.app)
		// dropped read: notes the pause for the screen only; unread, it isn't noted this time
		if loadErr == nil && (left || replicationWanted(stored)) {
			paused = runner.lease.pausedWithout(holder.Paired, runner.started, time.Now())
			pausing = holder.Paired && !paused
		}
	}
	runner.setStatus(func(status *replicationStatus) { status.Paused = paused && status.State != replicationStateMoved })
	runner.handingOver.Store(session != nil && session.handoverPaused.Load())
	runner.notePaused(paused)
	return pausing
}

// serverHandingOver is whether what this server takes no changes for is its
// standby, asked to take over: the screens say so, rather than that its place
// is out of reach.
func serverHandingOver(app core.App) bool {
	runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner)
	return ok && runner.handingOver.Load()
}

// replicationPaused is whether this server takes no changes for now: a
// paired primary that can't raise its beat.
func replicationPaused(app core.App) bool {
	runner, ok := app.Store().Get(replicationRunnerStoreKey).(*replicationRunner)
	// Judged at the request too: a primary waking from a sleep takes no
	// change before its beat goes out again, which reads the owner first.
	return ok && (runner.paused.Load() || runner.lease.staleNow(time.Now()) || runner.unknownTooLong(time.Now()))
}

func replicationStatusOfRunner(runner *replicationRunner) replicationStatus {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	return runner.status
}
