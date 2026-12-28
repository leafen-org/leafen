package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// A database of a replica put back as of its last change, or, where a file of
// the way there is gone or damaged, as of the last moment that is whole: the
// changes after it can't be made out, and a database put together over the
// gap would be no database. How far it goes is told (replicaLacks), and it is
// put back only so far as whoever restores it agreed to.

// replicaReach is how far a database's replica restores where not to its last
// change; at is zero where it restores to no moment at all.
type replicaReach struct {
	name string
	at   time.Time
	// last is the last transaction the replica holds, past the gap or not.
	last ltx.TXID
	// unsaid is one the replica has nothing of and its server, of a version
	// before, didn't say whether it was to (replica_contents.go).
	unsaid bool
	// own is one a standby holds of its own that the replica's isn't a copy of
	// (replica_standby_own.go); at is when that one was made.
	own bool
	// unsent is one whose server had changes after at that never got there.
	unsent bool
}

// replicaRestoreAgain is how long a database that doesn't restore is waited
// for before it is tried again: the server that writes it may have put its
// files together as they were read.
const replicaRestoreAgain = 2 * time.Second

// restoreReplicaDatabase restores a database of a replica, checked, to output.
func restoreReplicaDatabase(ctx context.Context, app core.App, client *replicaStoreClient, name, output string) (*replicaReach, error) {
	options := litestream.NewRestoreOptions()
	options.OutputPath = output
	options.IntegrityCheck = litestream.IntegrityCheckQuick
	restore := func() error { return readingReplica(app, client, name).Restore(ctx, options) }
	err := restore()
	if !replicaDatabaseDamaged(err) {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(replicaRestoreAgain):
	}
	if err = restore(); !replicaDatabaseDamaged(err) {
		return nil, err
	}
	// A place that went meanwhile has nothing to go by.
	if owner, err := readReplicaOwner(client.store); err != nil {
		return nil, err
	} else if owner == nil {
		return nil, errReplicaMissing
	}
	app.Logger().Warn("replica: a database doesn't restore to its last change; looking for how far it does", "database", name, "error", err)
	whole := &replicaWholeClient{replicaStoreClient: client, damaged: map[replicaPieceName]bool{}}
	txid, reach, err := whole.reach(ctx)
	if err != nil {
		return nil, err
	}
	reach.name = name
	if txid == 0 {
		return &reach, nil
	}
	options.TXID = txid
	reading := readingReplica(app, client, name)
	reading.Client = whole
	if err := reading.Restore(ctx, options); replicaDatabaseDamaged(err) {
		reach.at = time.Time{}
	} else if err != nil {
		return nil, err
	}
	return &reach, nil
}

// replicaDatabaseDamaged is whether a database didn't restore for what its
// replica holds.
func replicaDatabaseDamaged(err error) bool {
	return errors.Is(err, litestream.ErrTxNotAvailable) || damagedBackup(err)
}

type replicaPieceName struct {
	level    int
	min, max ltx.TXID
}

// replicaWholeClient reads a database's replica without the files of it that
// aren't whole.
type replicaWholeClient struct {
	*replicaStoreClient
	damaged map[replicaPieceName]bool
}

func (client *replicaWholeClient) LTXFiles(ctx context.Context, level int, seek ltx.TXID, metadata bool) (ltx.FileIterator, error) {
	files, err := client.replicaStoreClient.LTXFiles(ctx, level, seek, metadata)
	if err != nil {
		return nil, err
	}
	whole := []*ltx.FileInfo{}
	for files.Next() {
		if info := files.Item(); !client.damaged[replicaPieceName{info.Level, info.MinTXID, info.MaxTXID}] {
			whole = append(whole, info)
		}
	}
	return ltx.NewFileInfoSliceIterator(whole), files.Close()
}

// reach is the last transaction the replica restores to, 0 for none, with
// each file on the way there read to its end, and when it was made.
func (client *replicaWholeClient) reach(ctx context.Context) (ltx.TXID, replicaReach, error) {
	reach := replicaReach{}
	for {
		files := []*ltx.FileInfo{}
		for level := 0; level <= litestream.SnapshotLevel; level++ {
			listed, err := client.LTXFiles(ctx, level, 0, false)
			if err != nil {
				return 0, reach, err
			}
			for listed.Next() {
				info := listed.Item()
				files, reach.last = append(files, info), max(reach.last, info.MaxTXID)
			}
			if err := listed.Close(); err != nil {
				return 0, reach, err
			}
		}
		last := replicaFilesReach(files)
		if last == 0 {
			return 0, reach, nil
		}
		plan, err := replicaRestorePlan(ctx, client, last)
		if err != nil {
			return 0, reach, fmt.Errorf("finding the way to transaction %s: %w", last, err)
		}
		damaged := false
		for _, info := range plan {
			made, err := client.madeAt(ctx, info)
			if errors.Is(err, context.Canceled) || err != nil && !damagedBackup(err) {
				return 0, reach, err
			}
			if err != nil {
				client.damaged[replicaPieceName{info.Level, info.MinTXID, info.MaxTXID}], damaged = true, true
				break
			}
			reach.at = made
		}
		if !damaged {
			return last, reach, nil
		}
	}
}

// madeAt reads a file of the replica to its end, whose checksum it is checked
// against, and gives when the last change in it was made.
func (client *replicaWholeClient) madeAt(ctx context.Context, info *ltx.FileInfo) (time.Time, error) {
	reader, err := client.OpenLTXFile(ctx, info.Level, info.MinTXID, info.MaxTXID, 0, 0)
	if err != nil {
		return time.Time{}, err
	}
	decoder := ltx.NewDecoder(reader)
	if err := errors.Join(decoder.Verify(), reader.Close()); err != nil {
		return time.Time{}, err
	}
	return time.UnixMilli(decoder.Header().Timestamp).UTC(), nil
}

// replicaFilesReach is the last transaction that files lead to one after
// another, from the first of all or from a whole copy.
func replicaFilesReach(files []*ltx.FileInfo) ltx.TXID {
	reached := ltx.TXID(0)
	goOn := func(from ltx.TXID) {
		for on := true; on; {
			on = false
			for _, info := range files {
				if info.Level != litestream.SnapshotLevel && info.MinTXID <= from+1 && info.MaxTXID > from {
					from, on = info.MaxTXID, true
				}
			}
		}
		reached = max(reached, from)
	}
	goOn(0)
	for _, info := range files {
		if info.Level == litestream.SnapshotLevel {
			goOn(info.MaxTXID)
		}
	}
	return reached
}
