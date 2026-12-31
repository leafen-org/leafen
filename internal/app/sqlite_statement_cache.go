package app

import (
	"container/list"
	"context"
	"database/sql"
	"database/sql/driver"
	"hash/maphash"
	"path/filepath"
	"reflect"
	"strconv"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/datafiles"
)

// Statements stay compiled on their connection (2026-10-14 load
// measurement): database/sql prepares, runs and finalizes a statement each
// time it isn't prepared beforehand, and SQLite compiles a statement with
// the triggers of the tables it writes — a block's upsert compiled six
// trigger programs on every change, 1.65 ms against 0.46 ms once compiled,
// and the one write connection every change waits for spent most of its
// time compiling. Each data connection keeps the statements it ran last, by
// their text, and runs them again (the driver resets one after each use); a
// statement whose rows are still being read is prepared afresh as before. A
// long one — compiled, some ten times its text — is kept only from the
// second time its connection runs it, so one written for a single run, a
// list of thousands of values, isn't, and one past
// sqliteLongStatementCacheMaxBytes never is (2026-12-15: the share window's
// 38 KB read of the people to invite, run at each opening and each name
// typed, was compiled every time — a tenth of the server's time while a page
// was shared one by one). A compiled statement with triggers is large,
// so the one write connection keeps the most; a read connection keeps as
// many as a request runs (2026-10-14: with 24, a database query compiled a
// sixth of its statements again each time).
//
// The data database is also read through a memory map: SQLite as modernc
// builds it keeps every connection's pages in one cache behind one lock,
// and under 200 concurrent database queries half the server's time went to
// that lock; a read through the map takes no lock. The data database never
// shrinks under a mapping (no auto-vacuum, no VACUUM of it); a disk failing
// under the map stops the server rather than failing a request.

const (
	sqliteWriteStatementCacheSize = 256
	sqliteReadStatementCacheSize  = 128
	sqliteStatementCacheMaxBytes  = 16 << 10
	// A statement past sqliteStatementCacheMaxBytes, up to this, is kept from
	// its second run on a connection, which remembers the last
	// sqliteLongStatementsSeen of them it ran once.
	sqliteLongStatementCacheMaxBytes = 64 << 10
	sqliteLongStatementsSeen         = 64
	dataDatabaseFile                 = "data.db"
)

// dataDatabaseOpens counts the data database's openings by path:
// PocketBase opens its read pool first and its write connection second
// (core.BaseApp.initDataDB).
var dataDatabaseOpens = struct {
	sync.Mutex
	byPath map[string]int
}{byPath: map[string]int{}}

// pocketBaseDBConnect opens PocketBase's databases as it does
// (core.DefaultDBConnect), each connection finding the files SQLite keeps
// beside one there (datafiles.OpenDatabase), and the data one keeping its
// statements compiled.
func pocketBaseDBConnect(dbPath string) (*dbx.DB, error) {
	if filepath.Base(dbPath) != dataDatabaseFile {
		db, err := datafiles.OpenDatabase(pocketBaseDSN(dbPath, 32000))
		if err != nil {
			return nil, err
		}
		return dbx.NewFromDB(db, "sqlite"), nil
	}
	dataDatabaseOpens.Lock()
	dataDatabaseOpens.byPath[dbPath]++
	writer := dataDatabaseOpens.byPath[dbPath]%2 == 0
	dataDatabaseOpens.Unlock()
	if writer {
		// The one write connection starts its transactions holding the
		// write lock: another writer — the continuous replica's checkpoints
		// (replica_runner.go) — then makes a transaction that reads first
		// wait for the lock rather than fail when it goes on to write. Its
		// checkpoints are taken apart from its commits (wal_checkpoint.go).
		return leafenDBConnectBeginning(dbPath, sqliteWriteStatementCacheSize, "immediate", "wal_autocheckpoint(0)")
	}
	return leafenDBConnect(dbPath, sqliteReadStatementCacheSize)
}

// pocketBaseDSN names a database with PocketBase's pragmas, as
// core.DefaultDBConnect gives them, and a connection's page cache in KiB.
func pocketBaseDSN(dbPath string, cacheKiB int64) string {
	return dbPath + "?_pragma=busy_timeout(" + strconv.FormatInt(sqliteBusyTimeout.Milliseconds(), 10) + ")" +
		"&_pragma=journal_mode(WAL)&_pragma=journal_size_limit(200000000)" +
		"&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=temp_store(MEMORY)" +
		"&_pragma=cache_size(-" + strconv.FormatInt(cacheKiB, 10) + ")" + sqliteDefenseOn
}

// leafenDBConnect opens the data database with PocketBase's pragmas and
// any more given, each connection keeping up to size statements compiled.
func leafenDBConnect(dbPath string, size int, pragmas ...string) (*dbx.DB, error) {
	return leafenDBConnectBeginning(dbPath, size, "", pragmas...)
}

// leafenDBConnectBeginning opens it with how its transactions begin as well
// ("immediate"), or SQLite's own way with "".
func leafenDBConnectBeginning(dbPath string, size int, begin string, pragmas ...string) (*dbx.DB, error) {
	// The page cache and the memory map follow the server's memory
	// (memory_plan.go): 32 MB a connection and a 2 GB map on a large machine.
	dsn := pocketBaseDSN(dbPath, sqlitePageCacheKiB()) + "&_pragma=mmap_size(" + strconv.FormatInt(sqliteMemoryMap(), 10) + ")"
	for _, pragma := range pragmas {
		dsn += "&_pragma=" + pragma
	}
	if begin != "" {
		dsn += "&_txlock=" + begin
	}
	caching, err := newStatementCachingConnector(dsn, size)
	if err != nil {
		return nil, err
	}
	if begin == "immediate" {
		// Its transactions take the write lock as they begin: the one write
		// connection, lent to one writer at a time (sqlite_write_gate.go).
		return openWriteConnection(caching), nil
	}
	return dbx.NewFromDB(sql.OpenDB(caching), "sqlite"), nil
}

type statementCachingConnector struct {
	connector driver.Connector
	size      int
	dsn       string
}

func newStatementCachingConnector(dsn string, size int) (*statementCachingConnector, error) {
	connector, err := datafiles.NewConnector(dsn)
	if err != nil {
		return nil, err
	}
	return &statementCachingConnector{connector: connector, size: size, dsn: dsn}, nil
}

func (connector *statementCachingConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := connector.open()
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (connector *statementCachingConnector) open() (*statementCachingConn, error) {
	conn, err := connector.connector.Connect(context.Background())
	if err != nil {
		return nil, err
	}
	return &statementCachingConn{inner: conn, size: connector.size, statements: map[string]*cachedStatement{}, order: list.New()}, nil
}

func (connector *statementCachingConnector) Driver() driver.Driver {
	return connector.connector.Driver()
}

type cachedStatement struct {
	stmt    driver.Stmt
	busy    bool
	element *list.Element
}

// statementCachingConn is one connection; database/sql uses a connection
// from one goroutine at a time, so its cache needs no lock. What it runs and
// prepares goes to the SQL trace as it compiles it, when there is one
// (sql_trace.go).
type statementCachingConn struct {
	inner      driver.Conn
	size       int
	statements map[string]*cachedStatement
	order      *list.List // the queries, most recently run first
	// The long statements run once and not kept, by their text's hash, the
	// oldest first (sqliteLongStatementCacheMaxBytes).
	longSeen  map[uint64]struct{}
	longOrder []uint64
}

// sqliteStatementHashSeed hashes the long statements a connection ran once.
var sqliteStatementHashSeed = maphash.MakeSeed()

// keepsLong says whether a statement too long to keep at its first run is
// kept now: it ran on this connection before, and isn't too long for that.
func (conn *statementCachingConn) keepsLong(query string) bool {
	if len(query) > sqliteLongStatementCacheMaxBytes {
		return false
	}
	hash := maphash.String(sqliteStatementHashSeed, query)
	if _, seen := conn.longSeen[hash]; seen {
		return true
	}
	if conn.longSeen == nil {
		conn.longSeen = map[uint64]struct{}{}
	}
	conn.longSeen[hash] = struct{}{}
	conn.longOrder = append(conn.longOrder, hash)
	if len(conn.longOrder) > sqliteLongStatementsSeen {
		delete(conn.longSeen, conn.longOrder[0])
		conn.longOrder = conn.longOrder[1:]
	}
	return false
}

// statement is the connection's compiled statement for a query, nil when it
// is in use or isn't kept.
func (conn *statementCachingConn) statement(ctx context.Context, query string) *cachedStatement {
	if entry, found := conn.statements[query]; found {
		if entry.busy {
			return nil
		}
		conn.order.MoveToFront(entry.element)
		return entry
	}
	if len(query) > sqliteStatementCacheMaxBytes && !conn.keepsLong(query) {
		return nil
	}
	preparer, ok := conn.inner.(driver.ConnPrepareContext)
	if !ok {
		return nil
	}
	stmt, err := preparer.PrepareContext(ctx, query)
	if err != nil {
		return nil
	}
	entry := &cachedStatement{stmt: stmt}
	entry.element = conn.order.PushFront(query)
	conn.statements[query] = entry
	for element := conn.order.Back(); conn.order.Len() > conn.size && element != nil; {
		previous := element.Prev()
		if oldest := conn.statements[element.Value.(string)]; !oldest.busy {
			_ = oldest.stmt.Close()
			delete(conn.statements, element.Value.(string))
			conn.order.Remove(element)
		}
		element = previous
	}
	return entry
}

func (conn *statementCachingConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	sqlTraceRan(query)
	entry := conn.statement(ctx, query)
	if entry == nil {
		if execer, ok := conn.inner.(driver.ExecerContext); ok {
			return execer.ExecContext(ctx, query, args)
		}
		return nil, driver.ErrSkip
	}
	execer, ok := entry.stmt.(driver.StmtExecContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	entry.busy = true
	defer func() { entry.busy = false }()
	return execer.ExecContext(ctx, args)
}

func (conn *statementCachingConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	sqlTraceRan(query)
	entry := conn.statement(ctx, query)
	if entry == nil {
		if queryer, ok := conn.inner.(driver.QueryerContext); ok {
			return queryer.QueryContext(ctx, query, args)
		}
		return nil, driver.ErrSkip
	}
	queryer, ok := entry.stmt.(driver.StmtQueryContext)
	if !ok {
		return nil, driver.ErrSkip
	}
	entry.busy = true
	rows, err := queryer.QueryContext(ctx, args)
	if err != nil {
		entry.busy = false
		return nil, err
	}
	return &cachedStatementRows{Rows: rows, entry: entry}, nil
}

func (conn *statementCachingConn) Prepare(query string) (driver.Stmt, error) {
	sqlTraceRan(query)
	return conn.inner.Prepare(query)
}

func (conn *statementCachingConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	sqlTraceRan(query)
	if preparer, ok := conn.inner.(driver.ConnPrepareContext); ok {
		return preparer.PrepareContext(ctx, query)
	}
	return conn.inner.Prepare(query)
}

func (conn *statementCachingConn) Begin() (driver.Tx, error) {
	return conn.inner.Begin()
}

func (conn *statementCachingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if beginner, ok := conn.inner.(driver.ConnBeginTx); ok {
		return beginner.BeginTx(ctx, opts)
	}
	return conn.inner.Begin()
}

func (conn *statementCachingConn) Close() error {
	for query, entry := range conn.statements {
		_ = entry.stmt.Close()
		delete(conn.statements, query)
	}
	conn.order.Init()
	return conn.inner.Close()
}

func (conn *statementCachingConn) Ping(ctx context.Context) error {
	if pinger, ok := conn.inner.(driver.Pinger); ok {
		return pinger.Ping(ctx)
	}
	return nil
}

func (conn *statementCachingConn) ResetSession(ctx context.Context) error {
	if resetter, ok := conn.inner.(driver.SessionResetter); ok {
		return resetter.ResetSession(ctx)
	}
	return nil
}

func (conn *statementCachingConn) IsValid() bool {
	if validator, ok := conn.inner.(driver.Validator); ok {
		return validator.IsValid()
	}
	return true
}

// cachedStatementRows gives a kept statement back once its rows are read.
type cachedStatementRows struct {
	driver.Rows
	entry *cachedStatement
}

func (rows *cachedStatementRows) Close() error {
	err := rows.Rows.Close()
	rows.entry.busy = false
	return err
}

func (rows *cachedStatementRows) ColumnTypeDatabaseTypeName(index int) string {
	if typed, ok := rows.Rows.(driver.RowsColumnTypeDatabaseTypeName); ok {
		return typed.ColumnTypeDatabaseTypeName(index)
	}
	return ""
}

func (rows *cachedStatementRows) ColumnTypeLength(index int) (int64, bool) {
	if typed, ok := rows.Rows.(driver.RowsColumnTypeLength); ok {
		return typed.ColumnTypeLength(index)
	}
	return 0, false
}

func (rows *cachedStatementRows) ColumnTypeNullable(index int) (bool, bool) {
	if typed, ok := rows.Rows.(driver.RowsColumnTypeNullable); ok {
		return typed.ColumnTypeNullable(index)
	}
	return false, false
}

func (rows *cachedStatementRows) ColumnTypePrecisionScale(index int) (int64, int64, bool) {
	if typed, ok := rows.Rows.(driver.RowsColumnTypePrecisionScale); ok {
		return typed.ColumnTypePrecisionScale(index)
	}
	return 0, 0, false
}

func (rows *cachedStatementRows) ColumnTypeScanType(index int) reflect.Type {
	if typed, ok := rows.Rows.(driver.RowsColumnTypeScanType); ok {
		return typed.ColumnTypeScanType(index)
	}
	return reflect.TypeFor[any]()
}
