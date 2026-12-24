package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/datafiles"
)

// The documents' database's write-ahead log goes on past a stop where a
// replica sends from the data folder, so the replica takes up where it left
// off when the server starts again rather than sending the whole database
// once more. Litestream goes on from the log's place its last file ended at,
// and only while the log is still the one it read: a log started over or
// gone it can't follow, and it sends everything then. Two things lost the
// log. The server's last connection to the file, as it closed at a stop,
// put the log in the file and took the log away. And as the server
// started again, its own checkpoints (wal_checkpoint.go) copied the log into
// the file before the replica opened, so the next write started the log over.
//
// So the data folder's connections to a file the replica sends from keep its
// log as they close (datafiles' replica_log.go), and at a stop a connection
// of the documents' database's own opens before the replica sends its last
// changes and closes after every other one: the last to close, it puts the
// log in the file as before, and keeps the log beside it, whole — the file
// holds every change, and the log holds nothing more. And at a
// start, the server's checkpoints wait until the replica has opened the file,
// for two minutes or a log of replicaLogHoldMostBytes at most: a replica that
// doesn't open by then — its place gone, replication turned off — has the
// file checkpointed as before. Litestream itself tells whether the log it
// finds is the one it read (a log started over or cut while it was away is
// sent whole), so nothing here can make it skip a change; at worst it sends
// everything, as it did at every start before.

const (
	replicaLogHoldLongest   = 2 * time.Minute
	replicaLogHoldMostBytes = 64 << 20
	replicaLogHoldStoreKey  = "leafen.replicaLogHold"
)

// replicaLogHold is when the server's checkpoints of the documents' database
// wait until: decided the first time they ask, as the data opens.
type replicaLogHold struct {
	once  sync.Once
	mu    sync.Mutex
	until time.Time
}

func replicaLogHoldOf(app core.App) *replicaLogHold {
	return app.Store().GetOrSet(replicaLogHoldStoreKey, func() any { return &replicaLogHold{} }).(*replicaLogHold)
}

// replicaLogHeld is whether the server's checkpoints of the documents'
// database wait for the replica now, its log being so long: from the start,
// where a replica sent from the data folder before (its working state is
// there), until it opens again.
func replicaLogHeld(app core.App, logBytes int64) bool {
	hold := replicaLogHoldOf(app)
	hold.once.Do(func() {
		if _, err := os.Stat(filepath.Join(app.DataDir(), datafiles.ReplicaState(dataDatabaseFile))); err == nil {
			hold.mu.Lock()
			hold.until = time.Now().Add(replicaLogHoldLongest)
			hold.mu.Unlock()
		}
	})
	hold.mu.Lock()
	defer hold.mu.Unlock()
	return logBytes < replicaLogHoldMostBytes && time.Now().Before(hold.until)
}

// releaseReplicaLog lets the checkpoints go: the replica has opened the files
// and runs, or none sends from here.
func releaseReplicaLog(app core.App, runs bool) {
	datafiles.ReplicaRuns(runs)
	hold := replicaLogHoldOf(app)
	hold.once.Do(func() {})
	hold.mu.Lock()
	hold.until = time.Time{}
	hold.mu.Unlock()
}

// keepReplicaLog opens the stop's connection that keeps the documents'
// database's log, where a replica sends from the data folder: the data
// folder's connections to such a file keep its log as they close
// (datafiles' replica_log.go), and this one sets no size limit for it, as the
// server's own do (sqlite_statement_cache.go). The function it answers closes
// it, once every other connection to the file has closed.
func keepReplicaLog(app core.App) func() {
	dataDir := app.DataDir()
	if _, err := os.Stat(filepath.Join(dataDir, datafiles.ReplicaState(dataDatabaseFile))); err != nil {
		return func() {}
	}
	database, err := datafiles.OpenDatabase(filepath.Join(dataDir, dataDatabaseFile) + "?_pragma=busy_timeout(0)")
	if err != nil {
		return func() {}
	}
	database.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// It holds the file open from its first read on, as each connection does.
	var tables int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master`).Scan(&tables); err != nil {
		app.Logger().Warn("replica: the database's log isn't kept past the stop; the replica sends it whole at the next start", "error", err)
		_ = database.Close()
		return func() {}
	}
	return func() { _ = database.Close() }
}
