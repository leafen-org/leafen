package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// The databases of a replica compared with its place (replica_files_compare.go):
// whether what is there of each restores to where it was sent. Litestream goes
// by what it sent, and a gap in it, or a file cut short, let no restore
// through until the next day's whole copy, of the documents' database or of a
// service's file alike. A whole copy as of now, sent at once, is where a
// restore begins from then on; the transactions go on from where they were, so
// a standby that follows them does as well.
//
// Where the place is a folder or a WebDAV server the files a restore would
// read are read to their end, as each ends with a checksum of itself; storage
// reached by an address alone holds a file whole or not at all, and is only
// asked for its listing.

const (
	// replicaPositionWait is how long a database's place in its replica is
	// waited for as a session starts.
	replicaPositionWait = time.Minute
	// replicaCompareTries is how many times a database is gone through whose
	// files are put together meanwhile, or that was sent whole.
	replicaCompareTries = 5
)

// errReplicaPieceDamaged is a file of a database's replica that isn't whole.
type errReplicaPieceDamaged struct {
	info *ltx.FileInfo
	err  error
}

func (damaged errReplicaPieceDamaged) Error() string {
	return fmt.Sprintf("the replica's %s of level %d isn't whole: %v",
		ltx.FormatFilename(damaged.info.MinTXID, damaged.info.MaxTXID), damaged.info.Level, damaged.err)
}

func (session *replicationSession) compareDatabases(ctx context.Context, pace *replicaComparePace) error {
	for _, database := range session.litestream.DBs() {
		if err := session.compareDatabase(ctx, pace, database); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(database.Path()), err)
		}
	}
	return nil
}

func (session *replicationSession) compareDatabase(ctx context.Context, pace *replicaComparePace, database *litestream.DB) error {
	sending, ok := database.Replica.Client.(*replicaStoreClient)
	if !ok {
		return nil
	}
	reading := &replicaStoreClient{store: replicaPacedStore{session.store, pace}, root: sending.root, key: session.key}
	for began, tries, gaps := time.Now(), 0, 0; ; {
		sent := database.Replica.Pos().TXID
		if sent == 0 && time.Since(began) > replicaPositionWait {
			// One nothing was sent of yet has nothing to compare.
			return nil
		}
		if sent > 0 {
			err := reading.readsTo(ctx, sent, session.files.mayGo)
			if err == nil {
				return nil
			}
			// A place that is away holds nothing: it is asked for its owner's mark.
			if err := errors.Join(ctx.Err(), session.guard(ctx)); err != nil {
				return err
			}
			if tries++; tries > replicaCompareTries {
				return err
			}
			var damaged errReplicaPieceDamaged
			switch {
			case errors.As(err, &damaged):
				// Left there, it would keep those around it from being put together.
				if err := sending.DeleteLTXFiles(ctx, []*ltx.FileInfo{damaged.info}); err != nil {
					return err
				}
				gaps = 2
			case errors.Is(err, litestream.ErrTxNotAvailable):
				gaps++
			case !errors.Is(err, fs.ErrNotExist):
				return err
			}
			if gaps == 2 {
				session.runner.app.Logger().Warn("replica: its place doesn't restore a database to where it was sent; sending all of it",
					"database", filepath.Base(database.Path()), "error", err)
				if _, err := database.Snapshot(ctx); err != nil {
					return err
				}
				session.files.comparing.tally.addDatabase(database)
				gaps = 0
				pace.again()
				continue
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(replicaVerifyAgain):
		}
		pace.again()
	}
}

// readsTo is an error where what the replica holds doesn't restore to a
// transaction; with whole, the files a restore would read are read.
func (client *replicaStoreClient) readsTo(ctx context.Context, sent ltx.TXID, whole bool) error {
	plan, err := replicaRestorePlan(ctx, client, sent)
	if err != nil || !whole {
		return err
	}
	for _, info := range plan {
		reader, err := client.OpenLTXFile(ctx, info.Level, info.MinTXID, info.MaxTXID, 0, 0)
		if err != nil {
			return err
		}
		err = ltx.NewDecoder(reader).Verify()
		if err = errors.Join(err, reader.Close()); damagedBackup(err) {
			return errReplicaPieceDamaged{info, err}
		} else if err != nil {
			return err
		}
	}
	return nil
}
