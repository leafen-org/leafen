package litestream

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Leafen's change to Litestream: writers go on while a snapshot of the whole
// database is taken as the next L0 file, and while a long WAL is copied into
// the database file.
//
// Upstream holds SQLite's write lock from the moment it fixes the snapshot's
// boundary, the last frame of the WAL it takes in, until every page has been
// read, compressed and synced: a second for fifty megabytes, half a minute for
// half a gigabyte, in which nobody's write goes through. The lock is needed for
// the boundary alone. With it held, the long-running read transaction is begun
// again: no commit comes between, so the reader stands at the boundary. From
// then on the reader keeps what the snapshot reads as it is, whoever writes:
//
//   - the WAL isn't started over, nor its frames up to the boundary
//     overwritten, while a reader stands in it;
//   - no checkpoint copies a frame past the reader's into the database file, so
//     a page read from the file is the page as of the boundary, and one with a
//     frame up to the boundary is read from the WAL.
//
// That holds for a reader that stands in the WAL. One that begins while every
// frame has been copied into the database file reads the file alone and
// doesn't keep the WAL: the next writer may start it over, and the position
// the snapshot ends at would be gone. So the lock is let go of only with a
// frame left that isn't in the file yet. Where there is none, one is written
// and the boundary taken again; and where that doesn't come out, because
// someone's checkpoint is always quicker, the lock is held throughout, as
// upstream does.
//
// A checkpoint is upstream's too: it holds the lock while it takes in the end
// of the WAL and copies all of it into the database file, seconds for a WAL an
// import has made large. backfillBesideWriters copies most of it before, the
// reader begun again further on each time.

// snapshotBoundaryTries is how often the boundary is taken again.
const snapshotBoundaryTries = 20

// lockSnapshotBoundary takes the write lock and fixes a snapshot's boundary. It
// answers the last frame within it with the lock let go of, or else the
// transaction that holds the lock, for the caller to end, and no frame.
func (db *DB) lockSnapshotBoundary(ctx context.Context) (*sql.Tx, int, error) {
	for try := 1; ; try++ {
		tx, err := db.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, 0, fmt.Errorf("begin snapshot barrier: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO _litestream_lock (id) VALUES (1);`); err != nil {
			_ = rollback(tx)
			return nil, 0, fmt.Errorf("acquire snapshot barrier: %w", err)
		}
		frameN, err := db.releaseSnapshotBarrier(ctx, tx)
		if err != nil {
			_ = rollback(tx)
			return nil, 0, err
		} else if frameN > 0 {
			return nil, frameN, nil
		} else if try == snapshotBoundaryTries {
			return tx, 0, nil
		}
		if err := rollback(tx); err != nil {
			return nil, 0, fmt.Errorf("rollback snapshot barrier: %w", err)
		}
		if err := db.bumpLitestreamSeq(ctx); err != nil {
			return nil, 0, fmt.Errorf("write a frame to snapshot up to: %w", err)
		}
	}
}

// releaseSnapshotBarrier begins the long-running read transaction again at the
// last committed frame, with the write lock held by barrier, and lets go of the
// lock. It answers that frame, or 0 with the lock still held where the reader
// wouldn't keep the WAL.
func (db *DB) releaseSnapshotBarrier(ctx context.Context, barrier *sql.Tx) (int, error) {
	// The one before stands until the new one does: the WAL is never without.
	before := db.rtx
	db.rtx = nil
	if err := db.acquireReadLock(ctx); err != nil {
		db.rtx = before
		return 0, fmt.Errorf("begin read transaction at the snapshot boundary: %w", err)
	}
	if before != nil {
		if err := rollback(before); err != nil {
			return 0, fmt.Errorf("release the read transaction before: %w", err)
		}
	}

	// Frames are only ever added to what the database file has of the WAL, so
	// one missing there now was missing as the reader began.
	frameN, copiedN, err := db.walFrames(ctx)
	if err != nil || copiedN >= frameN {
		return 0, err
	}
	if err := rollback(barrier); err != nil {
		return 0, fmt.Errorf("rollback snapshot barrier: %w", err)
	}
	return frameN, nil
}

// verifySnapshotReader says whether the read transaction a snapshot was read
// beside stood until its last page: without it a page may be from after the
// boundary, and the WAL's header alone wouldn't tell.
func (db *DB) verifySnapshotReader(ctx context.Context, reader *sql.Tx) error {
	if reader == nil || db.rtx != reader {
		return errors.New("read transaction ended while copying pages")
	}
	var n int
	if err := reader.QueryRowContext(ctx, `SELECT COUNT(1) FROM _litestream_seq;`).Scan(&n); err != nil {
		return fmt.Errorf("read transaction ended while copying pages: %w", err)
	}
	return nil
}

const (
	// besideWritersFrameN is how much of the WAL is left to a checkpoint that
	// holds the write lock.
	besideWritersFrameN = 4000
	// besideWritersPasses is how often what came meanwhile is copied too, by
	// writers as quick as the disk.
	besideWritersPasses = 5
)

// backfillBesideWriters copies a long WAL into the database file while others
// write. Each pass takes the WAL in up to its end first, so no page the file
// has then is from after what the next L0 file goes up to, and begins the
// long-running read transaction again there; only frames before the reader are
// copied, and the WAL isn't started over while it stands.
func (db *DB) backfillBesideWriters(ctx context.Context, exec *syncExecutor) error {
	for range besideWritersPasses {
		if frameN, copiedN, err := db.walFrames(ctx); err != nil || frameN-copiedN <= besideWritersFrameN {
			return err
		}
		result, err := db.verifyAndSyncWithExecutor(ctx, true, exec, 0)
		if err != nil {
			return err
		}
		exec.applySyncResult(result)

		before := db.rtx
		db.rtx = nil
		if err := db.acquireReadLock(ctx); err != nil {
			db.rtx = before
			return fmt.Errorf("begin read transaction again: %w", err)
		}
		if frameN, copiedN, err := db.walFrames(ctx); err != nil || copiedN >= frameN {
			// Another copied all of it: a reader begun then wouldn't keep the WAL.
			after := db.rtx
			db.rtx = before
			return errors.Join(err, rollback(after))
		}
		if before != nil {
			if err := rollback(before); err != nil {
				return fmt.Errorf("release the read transaction before: %w", err)
			}
		}
		var busy, frameN, copiedN int
		if err := db.db.QueryRowContext(ctx, `PRAGMA main.wal_checkpoint(PASSIVE)`).Scan(&busy, &frameN, &copiedN); err != nil && !isSQLiteBusyError(err) {
			return fmt.Errorf("copy the wal: %w", err)
		}
	}
	return nil
}

// walFrames is the last frame of the WAL, and the last the database file has.
// Neither is known, 0, while another checkpoint is at it for longer.
func (db *DB) walFrames(ctx context.Context) (frameN, copiedN int, err error) {
	for range 10 {
		var busy int
		err := db.db.QueryRowContext(ctx, `PRAGMA main.wal_checkpoint(NOOP)`).Scan(&busy, &frameN, &copiedN)
		if err == nil && busy == 0 && frameN >= 0 {
			return frameN, copiedN, nil
		} else if err != nil && !isSQLiteBusyError(err) {
			return 0, 0, fmt.Errorf("query the wal's frames: %w", err)
		}
		select {
		case <-ctx.Done():
			return 0, 0, context.Cause(ctx)
		case <-time.After(time.Millisecond):
		}
	}
	return 0, 0, nil
}
