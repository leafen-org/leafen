package app

import "time"

// observe reads how far behind the replica is after a turn: the database's
// changes it lacks and the files not yet there, whichever waits longest. A
// place that fails is tried again as it was: the database's changes wait in
// its working folder, the files where they are, and both go out once the
// place answers.
func (runner *replicationRunner) observe(session *replicationSession, tickErr error) {
	err := tickErr
	if err == nil || logRunnerTurnWait(runner.app, "replica.files", err) {
		err = session.client.lastError()
	}
	now := time.Now()
	files := session.files.sending.state(now)
	databaseSince, behindSince := session.noteDatabaseBehind(now), files.waitingSince
	if behindSince.IsZero() || (!databaseSince.IsZero() && databaseSince.Before(behindSince)) {
		behindSince = databaseSince
	}
	if err == nil && behindSince.IsZero() {
		runner.setStatus(func(status *replicationStatus) {
			*status = replicationStatus{State: replicationStateRunning, LastSyncAt: files.allThereAt}
		})
		return
	}
	// A copy on its way is no change that stays: the first one of a large
	// database takes minutes on a slow line, and so does a large change.
	databaseStays := !databaseSince.IsZero() && now.Sub(databaseSince) >= replicaFailingAfter && !session.client.onItsWay(now)
	going := err == nil && !databaseStays && !files.stuck
	runner.setStatus(func(status *replicationStatus) {
		if !behindSince.IsZero() {
			status.BehindSince = behindSince
		}
		if databaseStays && (status.TroubleSince.IsZero() || databaseSince.Before(status.TroubleSince)) {
			status.TroubleSince = databaseSince
		}
		if !going {
			return
		}
		// What waits is on its way, however long a file takes. Until
		// everything was there once, the replica is still starting.
		status.TroubleSince, status.FailingSince, status.ErrorCode = time.Time{}, time.Time{}, ""
		if status.State = replicationStateRunning; status.LastSyncAt.IsZero() {
			status.State = replicationStateStarting
		}
	})
	if going {
		return
	}
	if err == nil {
		err = errReplicaStaysBehind
	}
	runner.failed(err)
}

// failed notes a start or a turn that didn't go: the screen shows it, and
// past a minute of trouble, administrators hear. It reports whether it noted
// one.
//
// A step the server's own store kept waiting — busy: another program, a
// backup or a long write holding a write lock, the log database's included,
// where the files' list is kept (replica_files.go) — is no failure of the
// replica, by the busy store's rule (runner_turn_wait.go): it is said as a
// wait and comes again, and counts toward neither the minute of trouble, the
// failing state nor administrators' notice; what counts there is what the
// replica's place answers and how far behind the replica is.
func (runner *replicationRunner) failed(err error) bool {
	if runnerTurnWaited(runner.app, "replica.run", err, diagnosticSourcePosition(1)) {
		return false
	}
	code := replicationErrorCode(err)
	now := time.Now()
	alert := false
	runner.setStatus(func(status *replicationStatus) {
		status.ErrorCode = code
		if status.BehindSince.IsZero() {
			status.BehindSince = now
		}
		if status.TroubleSince.IsZero() {
			status.TroubleSince = now
		}
		if now.Sub(status.TroubleSince) >= replicaFailingAfter || code == errorCodeReplicaOwnedElsewhere {
			if status.State != replicationStateFailing {
				status.FailingSince, alert = now, true
			}
			status.State = replicationStateFailing
		}
	})
	runner.app.Logger().Warn("replica: couldn't send changes", "error", err)
	if alert {
		if err := alertReplicationFailing(runner.app, code, now); err != nil {
			runner.app.Logger().Warn("replica: couldn't tell administrators", "error", err)
		}
	}
	return true
}
