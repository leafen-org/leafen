package app

import (
	"context"
	"time"
)

// The replica gone through again once a week. A place loses what it was
// given without a word — a disk that wears out, a folder someone tidied, a
// sync that took files away — and a replica was compared with what its place
// holds only as it was begun, taken over or found gone back: what went after
// that showed at the restore. What a week's turn asks of the place is what
// the first one does (replica_files_compare.go).
//
// It waits for a while in which the documents hardly change, so it goes beside
// nobody's work where it can, but no longer than a day: a server never still
// is gone through at the comparing's own pace. A week that passed while the
// server was off counts once.

const (
	replicaCompareAgain = 7 * 24 * time.Hour
	// replicaCompareStill is how long the documents hardly change before a
	// turn that is due begins, and replicaCompareLatest how long it waits for
	// that. Between two looks replicaCompareQuiet transactions at most are the
	// server's own, which it makes with nobody there.
	replicaCompareStill  = 10 * time.Minute
	replicaCompareLatest = 24 * time.Hour
	replicaCompareLook   = time.Minute
	replicaCompareQuiet  = 6
)

// waitToCompare waits until the replica is to be gone through again: asked
// to, or a week after it was. It is false once ctx ends.
func (session *replicationSession) waitToCompare(ctx context.Context) bool {
	look := time.NewTicker(replicaCompareLook)
	defer look.Stop()
	due := replicaCompareDue{}
	for {
		select {
		case <-ctx.Done():
			return false
		case <-session.compareAgain:
			return true
		case now := <-look.C:
			holder, err := loadReplicaHolder(session.runner.app.DataDir())
			// A mark that can't be read is read again at the next look.
			if err == nil && due.comes(now, time.UnixMilli(holder.Compared.At), uint64(session.database.Replica.Pos().TXID)) {
				return true
			}
		}
	}
}

// replicaCompareDue tells when a week's turn begins, look by look.
type replicaCompareDue struct {
	// since is when the turn was first seen due, still since when the
	// documents hardly change, and change their last transaction as of the
	// look before.
	since, still time.Time
	change       uint64
}

func (due *replicaCompareDue) comes(now, compared time.Time, change uint64) bool {
	if due.still.IsZero() || change > due.change+replicaCompareQuiet {
		due.still = now
	}
	due.change = change
	// Compared after now is a clock set back since.
	if gone := now.Sub(compared); gone >= 0 && gone < replicaCompareAgain {
		due.since = time.Time{}
		return false
	}
	if due.since.IsZero() {
		due.since = now
	}
	return now.Sub(due.still) >= replicaCompareStill || now.Sub(due.since) >= replicaCompareLatest
}
