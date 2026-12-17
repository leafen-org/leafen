package app

import (
	"errors"
	"time"
)

// What the screen shows of a standby's following, kept by the runner.

func (runner *replicationRunner) standbyStatus() standbyStatus {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	return runner.standby
}

func (runner *replicationRunner) setStandby(status standbyStatus) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	runner.standby = status
}

func (runner *replicationRunner) markTakingOver(taking bool) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	runner.standby.TakingOver = taking
}

// askTakeover asks a standby to take over now; false where it is asked already.
func (runner *replicationRunner) askTakeover() bool {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	asked := runner.standby.TakeoverAsked
	runner.standby.TakeoverAsked = true
	return !asked
}

// takeoverAsked is whether it was, heard once as the takeover begins: a turn
// that failed — the place not answering for a while as the files came — or
// that waits for files left it asked, as the screen says it is, where a
// failed turn took it away without a word (2026-12-16).
func (runner *replicationRunner) takeoverAsked() bool {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	asked := runner.standby.TakeoverAsked
	runner.standby.TakeoverAsked = false
	return asked
}

// noteStandby keeps what the screen shows of the standby's following.
func (runner *replicationRunner) noteStandby(session *standbySession, stored storedScheduledBackup, err error) {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	status := runner.standby
	status.PrimaryOrigin = stored.StandbyPrimaryOrigin
	// A takeover refused for the primary's data from before the schema
	// baseline stays said while this server follows: that data stays so.
	if status.ErrorCode != errorCodeDataBeforeSchemaBaseline {
		status.ErrorCode = ""
	}
	if err != nil {
		status.ErrorCode = replicationErrorCode(err)
		if errors.Is(err, errStandbyOlder) {
			status.ErrorCode = errorCodeStandbyVersionOlder
		}
	}
	if session != nil {
		if session.primary.Origin != "" {
			status.PrimaryOrigin = session.primary.Origin
			// The primary's beat, which only its holder writes, gives its
			// address now: one it changed is kept for when this server starts
			// again before the next beat (2026-10-20).
			if webOrigin(session.primary.Origin) != "" && session.primary.Origin != stored.StandbyPrimaryOrigin && stored.StandbyEnabled {
				keepStandbyPrimaryOriginBehind(runner.app, stored.StandbyPrimaryOrigin, session.primary.Origin)
			}
		}
		status.PrimaryVersion, status.PrimaryWaiting = session.primary.Version, session.primary.Waiting
		status.SeenPrimary = session.primary.Holder != ""
		status.PrimaryStill = session.watch.still(time.Now())
		status.Followed, status.FollowedAt = session.followed, session.followedAt
		status.DirectCheck = session.direct
		status.Coming = session.receiving.coming.left(time.Now())
	}
	runner.standby = status
}
