package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// Whether the place still restores to what was sent there. A place that went
// back to an older copy of itself — a share restored from a snapshot — leaves
// a gap no restore crosses, while every write still succeeds and the replica
// looks current (2026-10-18). It shows in the documents' database, which is
// looked at every minute; found twice in a row, ten seconds apart, all of the
// replica is compared with its place anew, which sends what went
// (replica_files_compare.go).

// replicaVerifyAgain is how soon a database that didn't restore is looked at
// again.
const replicaVerifyAgain = 10 * time.Second

func (session *replicationSession) verifyPlace(ctx context.Context) error {
	sent := session.database.Replica.Pos().TXID
	if going, _ := session.files.comparing.status(); going || sent == 0 {
		return nil
	}
	_, err := replicaRestorePlan(ctx, session.client, sent)
	if err == nil {
		session.verifyMisses = 0
		return nil
	}
	if !errors.Is(err, litestream.ErrTxNotAvailable) {
		// A place that can't be listed is unreachable, not gone back.
		return err
	}
	if session.verifyMisses++; session.verifyMisses < 2 {
		session.verifiedAt = time.Now().Add(replicaVerifyAgain - replicaVerifyEvery)
		return nil
	}
	session.verifyMisses = 0
	session.runner.app.Logger().Warn("replica: the place went back to an older copy of the replica; comparing all of it")
	select {
	case session.compareAgain <- struct{}{}:
	default:
	}
	return nil
}

// compare goes through the replica where it wasn't yet, and again whenever it
// is asked to and every week (replica_compare_weekly.go), until ctx ends.
func (session *replicationSession) compare(ctx context.Context, compared replicaCompared) {
	files := session.files
	for {
		files.compare(ctx, compared)
		session.tellCompared(ctx)
		if !session.waitToCompare(ctx) {
			return
		}
		if err := errors.Join(session.guard(ctx), forgetReplicaAside(session.store, time.Now()), forgetStandbyCopies(session.runner.app, time.Now())); err != nil {
			session.runner.app.Logger().Warn("replica: couldn't look through what is kept aside in its place", "error", err)
		}
		compared = replicaCompared{Place: compared.Place}
		files.comparing.goneThrough(0)
		if err := files.keepCompared(compared); err != nil {
			session.runner.app.Logger().Warn("replica: couldn't keep that it is compared again", "error", err)
		}
	}
}

// replicaRestorePlan is the files a restore to a transaction reads, or
// litestream.ErrTxNotAvailable where a gap keeps it from there.
func replicaRestorePlan(ctx context.Context, client litestream.ReplicaClient, sent ltx.TXID) ([]*ltx.FileInfo, error) {
	return litestream.CalcRestorePlan(ctx, client, sent, time.Time{}, slog.New(slog.DiscardHandler))
}
