package app

import (
	"errors"
	"io/fs"
	"path"
	"strconv"
	"time"

	"github.com/superfly/ltx"
)

// What a replica still holds of a database that went back only so far. The
// changes past a gap can't be put together here, but they are there: someone
// who finds the piece that is gone, or reads the rest by hand, has more than
// this server could restore. The server that took the replica over goes on
// after the last of them, and Litestream lets go of what came before: within
// the minute of the small files, of one that isn't whole as soon as it meets
// it, of all of them days after a whole copy. So those of such a database are
// moved aside in the place instead, each as it is let go of, and kept for
// replicaAsideKept. None waits for that: the server's own changes go
// meanwhile, and one a move was cut off at is moved the next time.

const (
	replicaAsideName = "kept"
	replicaAsideKept = 30 * 24 * time.Hour
)

// replicaAside is the databases whose files a server that took a replica over
// keeps aside, each to the last transaction it found there, in its mark.
type replicaAside struct {
	At        int64             `json:"at"`
	Databases map[string]uint64 `json:"databases"`
}

// aside is the databases a restore without what it lacks leaves behind there.
func (lacks *replicaLacks) aside(now time.Time) *replicaAside {
	if lacks == nil || len(lacks.databases) == 0 {
		return nil
	}
	aside := &replicaAside{At: now.UnixMilli(), Databases: map[string]uint64{}}
	for _, reach := range lacks.databases {
		// One this server held of its own lacks nothing of the replica's, and of
		// one whose last changes never came nothing more is there.
		if !reach.own && !reach.unsent {
			aside.Databases[reach.name] = uint64(reach.last)
		}
	}
	return aside
}

// replicaKept is where a database's files up to a transaction are kept.
type replicaKept struct {
	folder string
	to     ltx.TXID
}

// kept is where those of one database are, nil for one that keeps none.
func (aside *replicaAside) kept(name string, now time.Time) *replicaKept {
	if aside == nil || aside.Databases[name] == 0 || now.Sub(time.UnixMilli(aside.At)) >= replicaAsideKept {
		return nil
	}
	return &replicaKept{to: ltx.TXID(aside.Databases[name]),
		folder: scheduledBackupStoreJoin(replicaRoot(), replicaAsideName, strconv.FormatInt(aside.At, 10), name)}
}

// moveReplicaAside moves a file of the replica aside. Storage reached by an
// address copies it and then lets the first go: one cut off between the two
// left both.
func moveReplicaAside(store scheduledBackupStore, from, to string) error {
	there, err := store.Stat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if err := store.MakeDir(path.Dir(to)); err != nil {
		return err
	}
	if err = store.Rename(from, to); !errors.Is(err, fs.ErrExist) {
		return err
	}
	if kept, err := store.Stat(to); err != nil {
		return err
	} else if kept.Size == there.Size {
		return store.RemoveAll(from)
	}
	if err := store.RemoveAll(to); err != nil {
		return err
	}
	return store.Rename(from, to)
}

// forgetReplicaAside lets go of what was kept long enough.
func forgetReplicaAside(store scheduledBackupStore, now time.Time) error {
	kept := scheduledBackupStoreJoin(replicaRoot(), replicaAsideName)
	entries, err := store.List(kept)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	for _, entry := range entries {
		at, err := strconv.ParseInt(entry.Name, 10, 64)
		if err != nil || now.Sub(time.UnixMilli(at)) < replicaAsideKept {
			continue
		}
		if err := store.RemoveAll(scheduledBackupStoreJoin(kept, entry.Name)); err != nil {
			return err
		}
	}
	return nil
}
