package app

import (
	"context"
	"time"
)

// A standby asks its primary's place at every turn, and a place that takes
// what it is asked and answers nothing kept the turn, the standby's screen
// saying meanwhile what it said before: the primary there, its beat seen a
// moment ago. A standby waits for its place as its primary does
// (replica_place_silent.go): one silent for a while is said, and asked anew.
// When it takes over stays as it was — a place that isn't read says nothing of
// the primary, and a standby that starts again watches it from then on.

// beginStandby is startStandby, the place not answering it said meanwhile.
func (runner *replicationRunner) beginStandby(ctx context.Context, stored storedScheduledBackup) (session *standbySession, err error) {
	// The session's place ends with this context too, so it outlives the start.
	ctx, end := context.WithCancel(ctx)
	heard := &replicaPlaceHeard{}
	err = runner.besideStandbyPlace(ctx, "standby start", stored, heard, end, func() (err error) {
		session, err = runner.startStandby(ctx, stored, heard, end)
		return err
	})
	if err != nil {
		end()
		if session != nil {
			// Begun just as it was cut short: its place has ended.
			session.close()
		}
		return nil, err
	}
	return session, nil
}

// standbyTurn is the standby's turn (standbySession.tick), the same way.
func (runner *replicationRunner) standbyTurn(ctx context.Context, session *standbySession, stored storedScheduledBackup) (gone bool, err error) {
	began := time.Now()
	err = runner.besideStandbyPlace(ctx, "standby turn", stored, session.heard, session.end, func() (err error) {
		gone, err = session.tick(ctx, began)
		return err
	})
	return gone && err == nil, err
}

func (runner *replicationRunner) besideStandbyPlace(ctx context.Context, where string, stored storedScheduledBackup,
	heard *replicaPlaceHeard, cut context.CancelFunc, work func() error) error {
	began, still := time.Now(), runner.standbyStatus().PrimaryStill
	return runner.besidePlace(ctx, replicaPlaceWait{where: where, stored: stored, cut: cut, going: func() {},
		silentSince: func(now time.Time) time.Time { return heard.silentSince(began, now) },
		silent:      func(time.Time) { runner.standbyPlaceSilent(stored, still+time.Since(began)) },
	}, work)
}

// standbyPlaceSilent has the screen say that the place doesn't answer, and for
// how long the primary's beat hasn't been seen.
func (runner *replicationRunner) standbyPlaceSilent(stored storedScheduledBackup, still time.Duration) {
	code := replicationErrorCode(errReplicaPlaceSilent)
	runner.mu.Lock()
	said := runner.standby.ErrorCode == code
	if runner.standby.PrimaryOrigin == "" {
		runner.standby.PrimaryOrigin = stored.StandbyPrimaryOrigin
	}
	runner.standby.ErrorCode, runner.standby.PrimaryStill = code, still
	runner.mu.Unlock()
	if !said {
		runner.app.Logger().Warn("standby: the primary's place takes requests and answers none")
	}
}
