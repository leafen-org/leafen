package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

// An app's own data is one SQLite file the platform keeps for it and runs
// its SQL in: its worker sends a statement and its values through a host
// function (leafen_sql), and the platform answers with what it read or how
// many rows it changed. The file is the app's alone: on its one connection
// no other database may be attached — the limit SQLite holds (0), which
// stops ATTACH and VACUUM INTO alike — and the connection's authorizer
// refuses attaching, pragmas but a few that only read, functions that reach
// outside the file, and virtual tables but full-text search and R-trees.
// While the app's own SQL compiles and runs it may not begin or end a
// transaction: each host call runs in one of the platform's. The SQL runs in
// the server's own process, so what a value, a row and a statement may hold
// there, and how long it runs, is bounded too (appsql.go).

const (
	maxResultRows  = 1000
	maxResultBytes = 1 << 20
	statementLimit = 5 * time.Second
	// maxValueBytes bounds a string, a blob, a row and a statement's text: as
	// much as an answer carries. maxColumns bounds a row's columns, each of
	// which may hold that much.
	maxValueBytes = 1 << 20
	maxColumns    = 200
	// maxPattern bounds a LIKE or GLOB pattern: matching one runs to its end
	// whatever the time, so what it can take is bounded by its length.
	maxPattern = 500
	// migrationLimit is how long an app's steps may take as a version is
	// installed, or as the server starts on a file that lacks some.
	migrationLimit = 2 * time.Minute
)

// appData is an app's file, opened.
type appData struct {
	// turn is held by the one call using the file (take, give).
	turn chan struct{}
	db   *sql.DB
	conn *sql.Conn
	// handle is the connection to SQLite itself, and tls the thread SQLite's
	// own calls on it run as (appsql.go).
	handle uintptr
	tls    *libc.TLS
	// own is true while the app's own SQL compiles and runs (authorize).
	own bool
}

var readPragmas = map[string]bool{"table_info": true, "table_xinfo": true, "table_list": true, "index_list": true,
	"index_info": true, "index_xinfo": true, "foreign_key_list": true}

// modulePragmas are what full-text search and R-trees read of the file as
// they work for the app's statement; with a value one would set it.
var modulePragmas = map[string]bool{"data_version": true, "page_size": true}

var deniedFunctions = map[string]bool{"load_extension": true, "fts3_tokenizer": true, "readfile": true, "writefile": true, "edit": true}

var allowedModules = map[string]bool{"fts5": true, "rtree": true}

// openAppData opens (making it when it isn't there) an app's file.
func openAppData(ctx context.Context, path string) (*appData, error) {
	db, err := datafiles.OpenDatabase("file:" + path + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_defensive=1")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	data := &appData{turn: make(chan struct{}, 1), db: db, conn: conn, tls: libc.NewTLS()}
	if data.handle, err = rawHandle(conn); err != nil {
		data.close()
		return nil, err
	}
	for _, limit := range [][2]int{{sqlitelib.SQLITE_LIMIT_ATTACHED, 0}, {sqlitelib.SQLITE_LIMIT_LENGTH, maxValueBytes},
		{sqlitelib.SQLITE_LIMIT_SQL_LENGTH, maxValueBytes}, {sqlitelib.SQLITE_LIMIT_COLUMN, maxColumns},
		{sqlitelib.SQLITE_LIMIT_LIKE_PATTERN_LENGTH, maxPattern}} {
		if _, err := sqlite.Limit(conn, limit[0], limit[1]); err != nil {
			data.close()
			return nil, err
		}
	}
	err = conn.Raw(func(driverConn any) error {
		registerer, ok := driverConn.(sqlite.AuthorizerRegisterer)
		if !ok {
			return errors.New("the SQLite driver has no authorizer")
		}
		return registerer.RegisterAuthorizer(data.authorize)
	})
	if err != nil {
		data.close()
		return nil, err
	}
	return data, nil
}

func (data *appData) authorize(action sqlite.AuthorizerActionCode, arg1, arg2, _, _ string) sqlite.AuthorizerReturnCode {
	switch action {
	case sqlite.AuthAttach, sqlite.AuthDetach:
		return sqlite.AuthorizerDeny
	case sqlite.AuthTransaction, sqlite.AuthSavepoint:
		if data.own {
			return sqlite.AuthorizerDeny
		}
	case sqlite.AuthPragma:
		// The platform's own pragmas (the file's version) run outside the app's statements.
		if name := strings.ToLower(arg1); data.own && !readPragmas[name] && !(modulePragmas[name] && arg2 == "") {
			return sqlite.AuthorizerDeny
		}
	case sqlite.AuthFunction:
		if deniedFunctions[strings.ToLower(arg2)] {
			return sqlite.AuthorizerDeny
		}
	case sqlite.AuthCreateVTable, sqlite.AuthDropVTable:
		if !allowedModules[strings.ToLower(arg2)] {
			return sqlite.AuthorizerDeny
		}
	}
	return sqlite.AuthorizerOK
}

// close closes the file; a call waiting for its turn then finds the
// connection closed. The caller holds the turn, or nothing else holds data yet.
func (data *appData) close() {
	_ = data.conn.Close()
	_ = datafiles.CloseDatabase(data.db)
	data.tls.Close()
}

// steps is how many steps the file has run.
func (data *appData) steps(ctx context.Context) (int, error) {
	version := 0
	return version, data.conn.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version)
}

// errDataAhead refuses a version older than the app's data.
var errDataAhead = errors.New("the app's data is a later version's")

// migrate runs the steps the file hasn't run yet, all in one transaction
// with the file's version (PRAGMA user_version) moved past them: a step that
// fails, or their time passing, leaves the file as the version installed had
// it. keep is called just before a file that holds data changes, to keep a
// copy of it as it is.
func (data *appData) migrate(ctx context.Context, steps []string, keep func(from int) error) error {
	ctx, cancel := context.WithTimeout(ctx, migrationLimit)
	defer cancel()
	if err := data.take(ctx); err != nil {
		return err
	}
	defer data.give()
	version, err := data.steps(ctx)
	if err != nil {
		return err
	}
	if version > len(steps) {
		return fmt.Errorf("%w: it has %d steps and this version knows %d, and a version can't take steps back", errDataAhead, version, len(steps))
	}
	if version == len(steps) {
		return nil
	}
	if version > 0 {
		if err := keep(version); err != nil {
			return fmt.Errorf("a copy of the app's data before this version wasn't kept: %w", err)
		}
	}
	// The transaction's end is this function's alone, never ctx's: the driver
	// ending it as the time passes could come while the app's own rules hold.
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for index := version; index < len(steps); index++ {
		data.own = true
		_, err = tx.ExecContext(ctx, steps[index])
		data.own = false
		if ctx.Err() != nil {
			return fmt.Errorf("storage.migrations[%d]: the steps ran past %s", index, migrationLimit)
		}
		if err != nil {
			return fmt.Errorf("storage.migrations[%d]: %w", index, err)
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, len(steps))); err != nil {
		return err
	}
	return tx.Commit()
}
