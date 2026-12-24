package datafiles

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// A file the continuous replica sends from keeps its write-ahead log as its
// last connection closes. SQLite puts the log in the file then, as always —
// the file alone holds every change —, and would take the log away: the
// replica, opening the file again at the next start, goes on from the log's
// place its last file ended at, and finding no log, sends the whole file
// once more (Litestream tells a log started over or cut while it was away,
// and sends everything then, so a kept log never makes it skip a change). So
// each connection to such a file keeps it (SQLite's PERSIST_WAL): whole where
// the connection sets no size limit for it, as the services' files and the
// documents' database's stop connection (internal/app's replica_log_kept.go),
// emptied where it does. A file is the replica's while the replica's working
// state is beside it (ReplicaState).
//
// A connection opened before the replica began doesn't keep it, so the first
// stop after replication was turned on took every service's log away, and the
// next start sent all of them whole: a connection of its own to each of those
// files opens before the services close theirs and closes after them
// (keepReplicaLogs).

// replicaSendsFrom says whether the file a DSN names has the replica's working
// state beside it.
func replicaSendsFrom(dsn string) bool {
	path, query, _ := strings.Cut(dsn, "?")
	if uri, is := strings.CutPrefix(path, "file:"); is {
		uri, _, _ = strings.Cut(uri, "#")
		decoded, err := url.PathUnescape(uri)
		if err != nil || strings.HasPrefix(uri, "//") {
			return false
		}
		path = decoded
	}
	if path == "" || strings.HasPrefix(path, ":memory:") || strings.Contains(query, "immutable=1") {
		return false
	}
	info, err := os.Stat(filepath.Join(filepath.Dir(path), ReplicaState(filepath.Base(path))))
	return err == nil && info.IsDir()
}

// keepReplicaLogs opens a connection that keeps the log to each service's file
// the replica sends from; the function it answers closes them.
func keepReplicaLogs(ctx context.Context, dataDir string, services []File) func() {
	keeping := []*sql.DB{}
	for _, file := range services {
		path := filepath.Join(dataDir, file.Name)
		if _, err := os.Stat(path); err != nil || !replicaSendsFrom(path) {
			continue
		}
		db, err := OpenDatabase(path + "?_pragma=busy_timeout(0)")
		if err != nil {
			continue
		}
		db.SetMaxOpenConns(1)
		// It holds the file open from its first read on. One that can't is as
		// before: the replica sends the whole file at its next start.
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(new(int)); err != nil {
			_ = db.Close()
			continue
		}
		keeping = append(keeping, db)
	}
	return func() {
		for _, db := range keeping {
			_ = db.Close()
		}
	}
}
