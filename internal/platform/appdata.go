package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"leafen.org/leafen/internal/datafiles"
	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

// An app's own data is one SQLite file the platform keeps for it and runs
// its SQL in: its worker sends a statement and its values, or a batch of
// them, through a host function (leafen_sql), and the platform answers with
// what it read or how many rows it changed. The file is the app's alone: on
// its one connection no other database may be attached — the limit SQLite
// holds (0), which stops ATTACH and VACUUM INTO alike — and the connection's
// authorizer refuses attaching, pragmas but a few that only read, functions
// that reach outside the file, and virtual tables but full-text search and
// R-trees. While the app's own SQL compiles and runs it may not begin or end
// a transaction: each host call runs in one of the platform's, which would
// hold up the app's other calls for as long as a worker kept one open. The
// SQL runs in the server's own process, so what a value, a row and a
// statement may hold there, and how long it runs, is bounded too (appsql.go).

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
	// installed, or as the server starts on a file that lacks some, and
	// migrationEach how much longer for each GB its data holds: a step that
	// goes over every row takes as long as there are rows. The copy kept before
	// them isn't in it.
	migrationLimit = 2 * time.Minute
	migrationEach  = time.Minute
)

// migrationTime is how long the steps of a file of so many bytes may take.
func migrationTime(bytes int64) time.Duration {
	return migrationLimit + time.Duration(float64(migrationEach)*float64(bytes)/(1<<30))
}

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
	// own is true while the app's own SQL compiles and runs (authorize), and
	// wiping while what is let go of there is wiped (appdata_wiped.go).
	own, wiping bool
	// altered says the app's own SQL altered a table since it was last cleared,
	// and theirs that the app has tables of its own under the names the
	// platform keeps for its tables (appdata_hidden.go).
	altered, theirs bool
	// diskLow says nothing new is kept now (disk_room.go).
	diskLow func() bool
	// does is what SQLite said of what it compiled since it was last cleared (compileApp).
	does statementDoes
	// hooks are the driver's own ways into the connection, for within its Raw.
	hooks sqlite.HookRegisterer
	// later is what is known of the lines of what the app does later, with the
	// turn held (later_rows.go), and laterNext when the first of each row is
	// next, for the runner to read without it; laterChanges counts what changed
	// them, wakeLater has the runner look, and keepsLater says the file has them.
	later        laterCount
	laterNext    [2]atomic.Int64
	laterChanges atomic.Uint64
	wakeLater    func()
	keepsLater   atomic.Bool
	// emptyLog has the file's log emptied in a moment (appdata_wiped.go).
	emptyLog func()
	// unsettled says whether the file came back from a backup isn't known, or
	// what follows from it isn't done (restored_marks.go).
	unsettled atomic.Bool
	// stands is how many steps the file has taken, by its last migrate: a run of
	// a version of other steps changes nothing in it (inTurn).
	stands atomic.Int64
	// readers are the connections of the file that only read
	// (appdata_readers.go), nil in one of those.
	readers *dataReaders
}

var readPragmas = map[string]bool{"table_info": true, "table_xinfo": true, "table_list": true, "index_list": true,
	"index_info": true, "index_xinfo": true, "foreign_key_list": true}

// modulePragmas are what full-text search and R-trees read of the file as
// they work for the app's statement; with a value one would set it.
var modulePragmas = map[string]bool{"data_version": true, "page_size": true}

var deniedFunctions = map[string]bool{"load_extension": true, "fts3_tokenizer": true, "readfile": true, "writefile": true, "edit": true}

var allowedModules = map[string]bool{"fts5": true, "rtree": true}

// openAppData opens (making it when it isn't there) an app's file.
//
// It alone changes the file but for the replica's own marks (a server that
// keeps a copy of itself as it goes), so its transactions take their turn to
// write as they begin, as platform.db's do.
func openAppData(ctx context.Context, path string) (*appData, error) {
	data, err := connectAppData(ctx, "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_defensive=1&_txlock=immediate"+sqlClock())
	if err != nil {
		return nil, err
	}
	data.readers = newDataReaders(path)
	return data, nil
}

// connectAppData opens a connection to an app's file, held to the app's
// rules (authorize) and limits.
func connectAppData(ctx context.Context, address string) (*appData, error) {
	db, err := datafiles.OpenDatabase(address)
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
		if data.hooks, ok = driverConn.(sqlite.HookRegisterer); !ok {
			return errors.New("the SQLite driver has no hooks")
		}
		return registerer.RegisterAuthorizer(data.authorize)
	})
	if err != nil {
		data.close()
		return nil, err
	}
	return data, nil
}

func (data *appData) authorize(action sqlite.AuthorizerActionCode, arg1, arg2, _, within string) sqlite.AuthorizerReturnCode {
	if answer, hidden := data.hides(action, arg1, arg2, within); hidden {
		return answer
	}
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
		name := strings.ToLower(arg2)
		if deniedFunctions[name] {
			return sqlite.AuthorizerDeny
		}
		if name == "last_insert_rowid" {
			data.does.rowAsked = true
			data.does.asksRow = data.does.asksRow || within == ""
		}
	case sqlite.AuthInsert:
		// within is the trigger that puts the row in; making a table puts one in SQLite's own.
		if within == "" && !strings.HasPrefix(arg1, "sqlite_") {
			data.does.inserts++
			data.does.adds = true
		}
	case sqlite.AuthUpdate:
		if within == "" && !strings.HasPrefix(arg1, "sqlite_") {
			data.does.adds = true
		}
	case sqlite.AuthCreateTable, sqlite.AuthCreateIndex:
		data.does.adds = true
	case sqlite.AuthCreateVTable, sqlite.AuthDropVTable:
		if !allowedModules[strings.ToLower(arg2)] {
			return sqlite.AuthorizerDeny
		}
	}
	return sqlite.AuthorizerOK
}

// close closes the file; a call waiting for its turn then finds the
// connection closed. The caller holds the turn, or nothing else holds data
// yet. The connections that only read go first, once what they read is
// answered, so the last to go puts the file's log in it.
func (data *appData) close() {
	if data.readers != nil {
		data.readers.close()
	}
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
// it. It answers how many the file had taken before. keep is called just
// before a file that holds data changes, to keep a copy of it as it is.
func (data *appData) migrate(ctx context.Context, steps []string, keep func(from int) error) (from int, err error) {
	waiting, stop := context.WithTimeout(ctx, migrationLimit)
	defer stop()
	if err := data.take(waiting); err != nil {
		return 0, err
	}
	defer data.give()
	version, err := data.steps(ctx)
	if err != nil {
		return 0, err
	}
	if err := stepsFit(version, len(steps)); err != nil {
		return 0, err
	}
	if version == len(steps) {
		data.stands.Store(int64(version))
		return version, nil
	}
	if version > 0 {
		if err := keep(version); err != nil {
			return 0, fmt.Errorf("a copy of the app's data before this version wasn't kept: %w", err)
		}
	}
	bytes := int64(0)
	if err := data.conn.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count, pragma_page_size`).Scan(&bytes); err != nil {
		return 0, err
	}
	limit, whole := migrationTime(bytes), ctx
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	// The transaction's end is this function's alone, never ctx's: the driver
	// ending it as the time passes could come while the app's own rules hold.
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	data.altered = false
	for index := version; index < len(steps); index++ {
		done := func() {}
		if err = data.conn.Raw(func(any) error { done = data.runsOwn(); return nil }); err == nil {
			_, err = tx.ExecContext(ctx, steps[index])
		}
		done()
		switch {
		case whole.Err() != nil:
			return 0, fmt.Errorf("storage.migrations[%d]: the steps were cut off: whoever asked for them went away, or the server is stopping", index)
		case ctx.Err() != nil:
			return 0, fmt.Errorf("storage.migrations[%d]: the steps ran past %s", index, limit.Round(time.Second))
		}
		if err != nil {
			return 0, fmt.Errorf("storage.migrations[%d]: %w", index, err)
		}
	}
	if err := data.hiddenStays(); err != nil {
		return 0, fmt.Errorf("storage.migrations: %w", err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`PRAGMA user_version = %d`, len(steps))); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	data.stands.Store(int64(len(steps)))
	return version, nil
}
