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
	holds := replicaHolds{Lacking: files.lacking, Lost: files.lost}
	holds.Checking, holds.Percent = session.files.comparing.status()
	databaseSince, before := session.noteDatabaseBehind(now)
	behindSince := files.waitingSince
	if behindSince.IsZero() || (!databaseSince.IsZero() && databaseSince.Before(behindSince)) {
		behindSince = databaseSince
	}
	// Until everything was there once, the replica is still starting; from then
	// on all from before what waits longest is there, however much comes.
	left := replicaLeft{databases: session.databasesLeft()}
	state, there := replicationStateRunning, files.allThereAt
	if !files.once {
		left.files = files.left
	}
	if !files.once || len(left.databases) > 0 {
		state, there = replicationStateStarting, time.Time{}
	} else if !before {
		there = time.Time{}
	} else if !databaseSince.IsZero() && databaseSince.Before(there) {
		there = databaseSince
	}
	if err == nil && behindSince.IsZero() && state == replicationStateRunning {
		runner.setStatus(func(status *replicationStatus) {
			*status = replicationStatus{State: state, LastSyncAt: there, Holds: holds}
		})
		return
	}
	// A copy on its way is no change that stays: the first one of a large
	// database takes minutes on a slow line, and so does a large change.
	staysSince := session.staysSince()
	databaseStays := !staysSince.IsZero() && now.Sub(staysSince) >= replicaFailingAfter
	going := err == nil && !databaseStays && !files.stuck
	runner.setStatus(func(status *replicationStatus) {
		status.Holds, status.Left = holds, left
		if !behindSince.IsZero() {
			status.BehindSince = behindSince
		}
		if databaseStays && (status.TroubleSince.IsZero() || staysSince.Before(status.TroubleSince)) {
			status.TroubleSince = staysSince
		}
		if !going {
			return
		}
		// What waits is on its way, however long a file takes.
		status.TroubleSince, status.FailingSince, status.ErrorCode = time.Time{}, time.Time{}, ""
		status.State, status.LastSyncAt = state, there
	})
	if going {
		return
	}
	if err == nil {
		err = session.staysBehind()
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
