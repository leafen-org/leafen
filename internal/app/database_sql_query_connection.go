package app

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	sqliteDriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"leafen.org/leafen/internal/datafiles"
)

// A SQL query's statement — the agent's SQL as Leafen writes it again from
// the plan it judged (compileDatabaseSQLExecution) — runs on a connection
// that can only read, so what the judgement missed still changes nothing:
//
//   - The connection opens the data database read-only: a write, or a
//     PRAGMA that changes the file, fails whatever the statement says. The
//     read snapshots' query_only is a PRAGMA that a later statement can turn
//     off again; opening read-only is not.
//   - It attaches no other database file (SQLite's limit on the connection,
//     which no statement can raise), so ATTACH and VACUUM INTO fail too.
//   - Its connections are the SQL queries' own, so a setting a statement
//     changes on one reaches no other read of the server.
//
// It reads the job's rows as its earlier steps committed them, while the
// step's own transaction keeps the results as they are read (before
// 2026-11-28 the statement ran in that transaction, on the write
// connection). A serving server keeps two such connections, as queries run
// one at a time, each in its step's transaction; anywhere else a query opens
// one of its own and closes it after.

const (
	databaseSQLReadConnections  = 2
	databaseSQLReadPoolStoreKey = "leafen.databaseSQLReadPool"
)

// databaseSQLReadSource is the data database opened to read only, with the
// read settings of the server's other connections (sqlite_statement_cache.go).
func databaseSQLReadSource(app core.App) string {
	path := filepath.Join(app.DataDir(), dataDatabaseFile)
	return "file:" + (&url.URL{Path: filepath.ToSlash(path)}).EscapedPath() + "?mode=ro" +
		"&_pragma=busy_timeout(" + strconv.FormatInt(sqliteBusyTimeout.Milliseconds(), 10) + ")" +
		"&_pragma=query_only(1)&_pragma=temp_store(MEMORY)" +
		"&_pragma=cache_size(-" + strconv.FormatInt(sqlitePageCacheKiB(), 10) + ")" +
		"&_pragma=mmap_size(" + strconv.FormatInt(sqliteMemoryMap(), 10) + ")&_defensive=1"
}

// openDatabaseSQLReadPool keeps a serving server's SQL query connections; it
// connects none until a query runs. What logs the data database's
// statements (--dev) logs these too.
func openDatabaseSQLReadPool(app core.App) {
	opened, err := datafiles.OpenDatabase(databaseSQLReadSource(app))
	if err != nil {
		app.Logger().Warn("SQL query read connections unavailable; each query opens its own", "error", err)
		return
	}
	opened.SetMaxOpenConns(databaseSQLReadConnections)
	opened.SetMaxIdleConns(databaseSQLReadConnections)
	opened.SetConnMaxIdleTime(3 * time.Minute)
	db := dbx.NewFromDB(opened, "sqlite")
	if logged, ok := app.ConcurrentDB().(*dbx.DB); ok {
		db.QueryLogFunc = logged.QueryLogFunc
	}
	app.Store().Set(databaseSQLReadPoolStoreKey, db)
}

// closeDatabaseSQLReadPool closes them when the server stops.
func closeDatabaseSQLReadPool(app core.App) func(context.Context) error {
	return func(context.Context) error {
		db, ok := app.Store().Get(databaseSQLReadPoolStoreKey).(*dbx.DB)
		if !ok || db == nil {
			return nil
		}
		app.Store().Remove(databaseSQLReadPoolStoreKey)
		return db.Close()
	}
}

// queryDatabaseSQLReadOnly runs a SQL query's statement as written on a
// connection that only reads; release closes its rows and gives the
// connection back.
func queryDatabaseSQLReadOnly(
	ctx context.Context,
	app core.App,
	statement string,
	args []any,
) (rows *sql.Rows, release func(), err error) {
	db, kept := app.Store().Get(databaseSQLReadPoolStoreKey).(*dbx.DB)
	pool, done := (*sql.DB)(nil), func() {}
	if kept && db != nil {
		pool = db.DB()
	} else {
		if pool, err = datafiles.OpenDatabase(databaseSQLReadSource(app)); err != nil {
			return nil, nil, err
		}
		pool.SetMaxOpenConns(1)
		opened := pool
		done = func() { _ = opened.Close() }
	}
	conn, err := pool.Conn(ctx)
	if err != nil {
		done()
		return nil, nil, err
	}
	// Each time, as the limit is the connection's: no other database file.
	if _, err := sqliteDriver.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0); err != nil {
		_ = conn.Close()
		done()
		return nil, nil, err
	}
	// Its connections are not the data connections the SQL trace sees
	// (sql_trace.go), so it is traced here.
	sqlTraceRan(statement)
	started := time.Now()
	rows, err = conn.QueryContext(ctx, statement, args...)
	if kept && db != nil && db.QueryLogFunc != nil {
		db.QueryLogFunc(ctx, time.Since(started), statement, rows, err)
	}
	if err != nil {
		_ = conn.Close()
		done()
		return nil, nil, err
	}
	return rows, func() {
		_ = rows.Close()
		_ = conn.Close()
		done()
	}, nil
}
