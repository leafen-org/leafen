package app

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/benbjohnson/litestream"
)

// Litestream notes what it does through the logger of the database a
// replica belongs to, and a replica without one through the process's
// default logger, past the server's log. Every Litestream piece the server
// uses — the store a session sends with, a replica a restore or a standby
// reads — notes through replicaLogger instead: its warnings and errors in
// the server's log, named by their file, its routine notes left out.

// replicaCloseSyncWait is how long Litestream retries a file's last changes
// as a session closes, within the time the session has to end
// (replicaStopLimit): the documents' database's and each service's file's
// alike.
const replicaCloseSyncWait = 3 * time.Second

// replicaLogger is the server's log as Litestream notes into it.
func replicaLogger(app core.App) *slog.Logger {
	return slog.New(replicaLogHandler{inner: app.Logger().Handler()})
}

// newReplicaStore is the Litestream store a session sends its files with.
// The store puts its own logger and closing wait on each file it holds, as
// it is made and as it is given one later (replica_services.go
// addServices), over what the file had: so the session's go on the store
// itself, and every file — the documents' and each service's, from the
// start or registered while the session runs — notes its warnings and
// errors in the server's log, named by its file, and waits as long at the
// close. Litestream's own (the process's default logger, a thirty-second
// wait) wrote a service's file's routine notes and failures past the
// server's log.
func newReplicaStore(databases []*litestream.DB, logger *slog.Logger) *litestream.Store {
	store := litestream.NewStore(databases, litestream.CompactionLevels{
		{Level: 0}, {Level: 1, Interval: 30 * time.Second}, {Level: 2, Interval: 5 * time.Minute}, {Level: 3, Interval: time.Hour},
	})
	store.Logger = logger
	store.SetShutdownSyncTimeout(replicaCloseSyncWait)
	for _, database := range store.DBs() {
		database.SetLogger(logger.With(litestream.LogKeyDB, filepath.Base(database.Path())))
	}
	return store
}

// replicaDiskFree is the room Litestream has where it puts a file's changes
// together: after a full disk it tries again once there is enough.
func replicaDiskFree(folder string) (uint64, bool) {
	free, _, known := dataDiskSpace(folder)
	return free, known
}

// readingReplica is the replica of the file name that a server reads — a
// restore putting the file together (replica_restore.go assemble), a
// standby following it. It reads through a database it never opens, which
// carries the server's log named by that file: without one, what Litestream
// notes goes to the process's default output, past the server's log. Why a
// restore failed comes back as its error, which the restore itself notes.
func readingReplica(app core.App, client litestream.ReplicaClient, name string) *litestream.Replica {
	carrier := litestream.NewDB(filepath.Join(leafenTempDir(app.DataDir()), "replica-reading.db"))
	carrier.SetLogger(replicaLogger(app).With(litestream.LogKeyDB, name))
	return litestream.NewReplicaWithClient(carrier, client)
}

// replicaLogHandler passes on Litestream's warnings and errors, not its
// routine notes.
type replicaLogHandler struct{ inner slog.Handler }

func (handler replicaLogHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && handler.inner.Enabled(ctx, level)
}

func (handler replicaLogHandler) Handle(ctx context.Context, record slog.Record) error {
	// The server's log can't write a duration, and drops the whole line
	// (2026-11-04: the replica's "monitor error" lines of an outage were lost).
	readable := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Value.Kind() == slog.KindDuration {
			attr.Value = slog.StringValue(attr.Value.Duration().String())
		}
		readable.AddAttrs(attr)
		return true
	})
	return handler.inner.Handle(ctx, readable)
}

func (handler replicaLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return replicaLogHandler{inner: handler.inner.WithAttrs(attrs)}
}

func (handler replicaLogHandler) WithGroup(name string) slog.Handler {
	return replicaLogHandler{inner: handler.inner.WithGroup(name)}
}
