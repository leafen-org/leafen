package datafiles

import (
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
