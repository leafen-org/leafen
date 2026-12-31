package platform

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"modernc.org/libc"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"

	"leafen.org/leafen/internal/keptroom"
)

// A worker's SQL runs on its app's connection through SQLite's own calls
// rather than the Go driver's rows. The driver reads a value of a DATE,
// DATETIME or TIMESTAMP column into a time and loses the text the app wrote,
// stops watching the time once the first row is read, and copies a row
// whole before its size can be told. Here each of SQLite's five kinds of
// value goes to the app and back as it is, the time holds to the last row,
// and a value is measured before it is copied.
//
// In JSON a value is a string for text, a number for an integer (every digit
// of its 64 bits) or a real (always with a point or an exponent, so it
// stays a real when it comes back), null, and {"blob": "<base64>"} for
// bytes. true and false are 1 and 0, as SQLite has them.

// errDataBusy is a call that waited for its app's data past its time.
var errDataBusy = failure(failedBusy, "the app's data is busy: another of its calls is using it")

// errStatementLimit ends a call's statements at statementLimit, and not with their run.
var errStatementLimit = errors.New("the statements' own time is up")

// errDataClosed is a call whose app was removed, or whose server is stopping.
var errDataClosed = failure(failedBusy, "the app's data is closed")

// rawHandle is the SQLite connection the driver's connection holds.
func rawHandle(conn *sql.Conn) (uintptr, error) {
	handle := uintptr(0)
	err := conn.Raw(func(driverConn any) error {
		held := reflect.ValueOf(driverConn)
		if held.Kind() == reflect.Pointer {
			held = held.Elem()
		}
		if held.Kind() == reflect.Struct {
			if field := held.FieldByName("db"); field.IsValid() && field.Kind() == reflect.Uintptr {
				handle = uintptr(field.Uint())
			}
		}
		if handle == 0 {
			return errors.New("the SQLite driver doesn't give its connection's handle")
		}
		return nil
	})
	return handle, err
}

// run answers a worker's leafen_sql call: its statement or its batch of them,
// in one transaction of the platform's. later makes what the batch sets to be
// done later ready to go in with it (laterStatements).
func (data *appData) run(ctx context.Context, payload []byte, later func(ctx context.Context, statements []appStatement) error) ([]byte, error) {
	return data.answer(ctx, payload, later, false)
}

// runReading is run for an action that only reads: a statement that would
// change the app's data is refused. It asks a connection of its own
// (appdata_readers.go), so it waits for no change under way.
func (data *appData) runReading(ctx context.Context, payload []byte, later func(ctx context.Context, statements []appStatement) error) ([]byte, error) {
	reader, err := data.readers.take(ctx)
	if err != nil {
		return json.Marshal(asFailure(err))
	}
	defer data.readers.give(reader)
	return reader.answer(ctx, payload, later, true)
}

// answer runs what a worker sent, and tells it what came of it or why
// nothing did (sqlFailure).
func (data *appData) answer(ctx context.Context, payload []byte, later func(ctx context.Context, statements []appStatement) error, reading bool) ([]byte, error) {
	statements, batch, err := readSQL(payload)
	answers := [][]byte(nil)
	if err == nil {
		if err = later(ctx, statements); err != nil && ctx.Err() != nil {
			err = failure(failedTime, "%s", ended(ctx, "before its statements ran"))
		}
	}
	if err == nil {
		answers, err = data.inTurn(ctx, statements, batch, reading)
	}
	switch {
	case err != nil:
		return json.Marshal(asFailure(err))
	case batch:
		return slices.Concat([]byte(`{"results":[`), bytes.Join(answers, []byte(",")), []byte(`]}`)), nil
	}
	return answers[0], nil
}

// stepsKey is what a run's ctx says how many steps its version's data has by (ofSteps).
type stepsKey struct{}

// ofSteps is the ctx of a run of a version whose data has taken so many steps.
func ofSteps(ctx context.Context, steps int) context.Context {
	return context.WithValue(ctx, stepsKey{}, int64(steps))
}

// inTurn runs a call's statements once its turn at the app's data comes,
// within statementLimit for all of them. A run that ended already has no turn,
// nor has one that would change the data of another version's steps, which may
// mean something else by the same column.
func (data *appData) inTurn(ctx context.Context, statements []appStatement, batch, reading bool) (answers [][]byte, err error) {
	if over := ended(ctx, "before it asked for the app's data"); over != "" {
		return nil, failure(failedTime, "%s", over)
	}
	if err := data.take(ctx); err != nil {
		return nil, err
	}
	defer data.give()
	if steps, known := ctx.Value(stepsKey{}).(int64); known && !reading && steps != data.stands.Load() {
		return nil, failure(failedTime, "another version of the app was installed as this ran, and the data is that version's now")
	}
	limited, cancel := context.WithTimeoutCause(ctx, statementLimit, errStatementLimit)
	defer cancel()
	err = data.conn.Raw(func(any) (asked error) {
		answers, asked = data.ask(limited, statements, batch, reading)
		return asked
	})
	return answers, err
}

// take waits for the caller's turn at the app's data, while ctx lasts.
func (data *appData) take(ctx context.Context) error {
	select {
	case data.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return outOfTurn(ctx)
	}
}

// pastTime is why a statement, or a batch, was interrupted: its own time, or its run's end.
func pastTime(ctx context.Context, what string) *sqlFailure {
	if errors.Is(context.Cause(ctx), errStatementLimit) {
		return failure(failedTime, "the %s ran past %s", what, statementLimit)
	}
	return failure(failedTime, "%s", ended(ctx, "during the "+what))
}

// ask runs an app's statements in one transaction of the platform's, undone
// whole when one of them fails or their time passes.
func (data *appData) ask(ctx context.Context, statements []appStatement, batch, reading bool) ([][]byte, error) {
	// A transaction a failure left open, which none should, would refuse every later one.
	if sqlitelib.Xsqlite3_get_autocommit(data.tls, data.handle) == 0 {
		_ = data.plain("ROLLBACK")
	}
	// One that may change the data waits for its turn to write here, not in the middle (openAppData).
	begin := "BEGIN IMMEDIATE"
	if reading {
		begin = "BEGIN"
	}
	err := data.plain(begin)
	if err != nil && data.noRoom() {
		// A full disk has no room even for what SQLite keeps beside a file as it is
		// first read since the server started: with that, everything still reads and
		// can be deleted, while what would add more is refused (disk_room.go).
		defer keptroom.MakingRoom()()
		err = data.plain(begin)
	}
	if err != nil {
		return nil, err
	}
	data.altered = false
	later := data.later
	last := sqlitelib.Xsqlite3_last_insert_rowid(data.tls, data.handle)
	stop := interruptAfter(ctx, data.handle)
	answers, err := data.each(ctx, statements, batch, reading)
	// The interrupting ends before the transaction does: it must reach nothing but the app's statements.
	stop()
	if err == nil {
		err = data.hiddenStays()
	}
	if err == nil {
		err = data.plain("COMMIT")
	}
	if err != nil {
		if sqlitelib.Xsqlite3_get_autocommit(data.tls, data.handle) == 0 {
			_ = data.plain("ROLLBACK")
		}
		// What SQL's last_insert_rowid() says isn't part of a transaction: a row undone isn't the last one put in.
		sqlitelib.Xsqlite3_set_last_insert_rowid(data.tls, data.handle, last)
		data.later = later
		return nil, err
	}
	if data.later != later {
		data.laterKept()
	}
	return answers, nil
}

// each runs statements in their order, up to the first that fails, giving
// each the numbers of the rows it points at.
func (data *appData) each(ctx context.Context, statements []appStatement, batch, reading bool) ([][]byte, error) {
	answers, put := make([][]byte, len(statements)), make([]int64, len(statements))
	room := answerRoom{rows: maxResultRows, bytes: maxResultBytes}
	for index, each := range statements {
		for place, value := range each.args {
			if earlier, points := value.(rowOf); points {
				each.args[place] = put[earlier]
			}
		}
		err := error(nil)
		if answers[index], put[index], err = data.statement(ctx, each, batch, reading, &room); err == nil {
			continue
		}
		failed := asFailure(err)
		if ctx.Err() != nil {
			what := "statement"
			if batch {
				what = "batch"
			}
			failed = pastTime(ctx, what)
		}
		if batch {
			failed = failed.of(index)
		}
		return nil, failed
	}
	return answers, nil
}

// interruptAfter interrupts what a connection runs once ctx ends, again and
// again until stop is called: SQLite forgets an interrupt that comes
// between two statements. stop returns once no interrupt is left to come.
func interruptAfter(ctx context.Context, handle uintptr) (stop func()) {
	finished, left := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(left)
		defer guardedExit("interrupting an app's SQL")
		select {
		case <-finished:
			return
		case <-ctx.Done():
		}
		tls := libc.NewTLS()
		defer tls.Close()
		for {
			sqlitelib.Xsqlite3_interrupt(tls, handle)
			select {
			case <-finished:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return func() {
		close(finished)
		<-left
	}
}

// plain runs one of the platform's own statements, which has no values and
// reads no rows.
func (data *appData) plain(text string) error {
	source, err := libc.CString(text)
	if err != nil {
		return err
	}
	defer libc.Xfree(data.tls, source)
	if code := sqlitelib.Xsqlite3_exec(data.tls, data.handle, source, 0, 0, 0); code != sqlitelib.SQLITE_OK {
		return data.problem()
	}
	return nil
}

// problem is what last failed, in SQLite's own words.
func (data *appData) problem() error {
	reason := constraintReason(sqlitelib.Xsqlite3_extended_errcode(data.tls, data.handle))
	return failure(reason, "%s", libc.GoString(sqlitelib.Xsqlite3_errmsg(data.tls, data.handle)))
}

// statement runs one of the app's statements, held to the app's rules
// (authorize) from its compiling to its last row: its answer, and the number
// of the row it put in, 0 for none.
func (data *appData) statement(ctx context.Context, asked appStatement, batch, reading bool, room *answerRoom) ([]byte, int64, error) {
	if asked.later != nil {
		answer, err := data.setLater(ctx, *asked.later)
		return answer, 0, err
	}
	if strings.ContainsRune(asked.text, 0) {
		return nil, 0, errors.New("the statement holds a NUL character")
	}
	defer data.runsOwn()()
	source, err := libc.CString(asked.text)
	if err != nil {
		return nil, 0, err
	}
	defer libc.Xfree(data.tls, source)
	compiled, rest, does, err := data.compileApp(source)
	if err != nil {
		return nil, 0, err
	}
	if compiled == 0 {
		return nil, 0, errors.New("there is no statement")
	}
	defer sqlitelib.Xsqlite3_finalize(data.tls, compiled)
	writes := sqlitelib.Xsqlite3_stmt_readonly(data.tls, compiled) == 0
	if reading && writes {
		return nil, 0, errors.New("the manifest says this action only reads (reads): it can't change the app's data")
	}
	if does.adds && data.diskLow != nil && data.diskLow() {
		return nil, 0, failure(reasonDiskLow, "%s", errDiskLow.Message)
	}
	// What takes rows away is how room comes back, on a full disk as well.
	if writes && !does.adds {
		defer keptroom.MakingRoom()()
	}
	// It is the last row's, whichever statement put it in: the second of an order's lines would take the first's.
	if batch && does.asksRow {
		return nil, 0, errors.New(`last_insert_rowid() may be another statement's row: in a batch, give {"lastInsertId": <statement>} as a value`)
	}
	// What follows the statement may only be space, comments and its semicolon.
	for end := source + uintptr(len(asked.text)); rest < end; {
		another, after, err := data.compile(rest)
		if another != 0 {
			sqlitelib.Xsqlite3_finalize(data.tls, another)
		}
		if err != nil || another != 0 || after <= rest {
			if batch {
				return nil, 0, errors.New("a batch runs one statement in each of its places")
			}
			return nil, 0, errors.New("leafen_sql runs one statement a call: several go in a batch")
		}
		rest = after
	}
	if err := data.bind(compiled, asked.args); err != nil {
		return nil, 0, err
	}
	if !asked.changes {
		answer, err := data.read(ctx, compiled, room)
		return answer, 0, err
	}
	changed, row, err := data.change(ctx, compiled, does)
	switch {
	case err != nil:
		return nil, 0, err
	case asked.expects != nil && changed != *asked.expects:
		failed := failure(failedChanges, "the statement changed %d rows, not %d", changed, *asked.expects)
		failed.Changes = &changed
		return nil, 0, failed
	case asked.pointed && row == 0:
		return nil, 0, failure(failedNoNewRow, "the statement put in no new row, and a later one takes its number")
	}
	answer, err := json.Marshal(map[string]int64{"changes": changed, "lastInsertId": row})
	return answer, row, err
}

// statementDoes is what SQLite said of an app's statement as it compiled it (authorize).
type statementDoes struct {
	// inserts counts the tables it puts rows in itself, its triggers' apart: one, or none.
	inserts int
	// asksRow says it calls last_insert_rowid() itself, and rowAsked that it or a trigger it runs does.
	asksRow, rowAsked bool
	// adds says it puts rows in or changes them itself, or makes a table or an index.
	adds bool
}

// compileApp compiles the app's statement at source, and says what it does.
func (data *appData) compileApp(source uintptr) (compiled, rest uintptr, does statementDoes, err error) {
	data.does = statementDoes{}
	compiled, rest, err = data.compile(source)
	if err == nil && data.does.inserts > 1 {
		// An R-tree compiles statements of its own as it is first used, and
		// they were counted. With that done, only the app's is.
		sqlitelib.Xsqlite3_finalize(data.tls, compiled)
		data.does = statementDoes{}
		compiled, rest, err = data.compile(source)
	}
	return compiled, rest, data.does, err
}

// compile compiles the first statement at source, 0 for none, and says where
// the text after it starts.
func (data *appData) compile(source uintptr) (compiled, rest uintptr, err error) {
	const pointers = 16
	place := data.tls.Alloc(pointers)
	defer data.tls.Free(pointers)
	code := sqlitelib.Xsqlite3_prepare_v2(data.tls, data.handle, source, -1, place, place+8)
	if code != sqlitelib.SQLITE_OK {
		return 0, 0, data.problem()
	}
	return libc.AtomicLoadPUintptr(place), libc.AtomicLoadPUintptr(place + 8), nil
}

// bind gives a statement its values, as many as it takes.
func (data *appData) bind(compiled uintptr, args []any) error {
	if takes := int(sqlitelib.Xsqlite3_bind_parameter_count(data.tls, compiled)); takes != len(args) {
		return fmt.Errorf("the statement takes %d values and %d came", takes, len(args))
	}
	// SQLite keeps a copy of its own of what it is given (SQLITE_TRANSIENT).
	const copied = ^uintptr(0)
	for index, value := range args {
		place, code := int32(index+1), int32(sqlitelib.SQLITE_OK)
		switch typed := value.(type) {
		case nil:
			code = sqlitelib.Xsqlite3_bind_null(data.tls, compiled, place)
		case int64:
			code = sqlitelib.Xsqlite3_bind_int64(data.tls, compiled, place, typed)
		case float64:
			code = sqlitelib.Xsqlite3_bind_double(data.tls, compiled, place, typed)
		case string:
			held, err := libc.CString(typed)
			if err != nil {
				return err
			}
			code = sqlitelib.Xsqlite3_bind_text(data.tls, compiled, place, held, int32(len(typed)), copied)
			libc.Xfree(data.tls, held)
		case []byte:
			held, err := libc.CString(string(typed))
			if err != nil {
				return err
			}
			code = sqlitelib.Xsqlite3_bind_blob(data.tls, compiled, place, held, int32(len(typed)), copied)
			libc.Xfree(data.tls, held)
		}
		if code != sqlitelib.SQLITE_OK {
			return fmt.Errorf("args[%d]: %w", index, data.problem())
		}
	}
	return nil
}

// next goes to a statement's next row, false past the last.
func (data *appData) next(ctx context.Context, compiled uintptr) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch sqlitelib.Xsqlite3_step(data.tls, compiled) & 0xff {
	case sqlitelib.SQLITE_ROW:
		return true, nil
	case sqlitelib.SQLITE_DONE:
		return false, nil
	}
	return false, data.problem()
}

// change runs a statement to its end: how many rows it changed, and the
// number of the row it put in, the last of them, 0 for none.
//
// SQLite keeps the last new row's number until another is put in, so that
// after an INSERT OR IGNORE that put none in it still says some other row's.
// The number is taken away before the statement runs, and what stands there
// after is a new row's — but in one that puts no row in itself, where it is
// one of the index's a full-text search or an R-tree keeps.
func (data *appData) change(ctx context.Context, compiled uintptr, does statementDoes) (changed, row int64, err error) {
	changes, last := sqlitelib.Xsqlite3_total_changes64(data.tls, data.handle), sqlitelib.Xsqlite3_last_insert_rowid(data.tls, data.handle)
	before, sameAgain := int64(0), false
	if does.rowAsked && last != 0 {
		// The statement, or a trigger it runs, reads that number, so it stays: a
		// row put in under the very same one, in another table, is seen as it goes in.
		before = last
		data.hooks.RegisterPreUpdateHook(func(put sqlite.SQLitePreUpdateData) {
			sameAgain = sameAgain || put.Op == sqlitelib.SQLITE_INSERT && put.NewRowID == last && put.Depth() == 0
		})
		defer data.hooks.RegisterPreUpdateHook(nil)
	}
	sqlitelib.Xsqlite3_set_last_insert_rowid(data.tls, data.handle, before)
	for {
		more, err := data.next(ctx, compiled)
		if err != nil {
			return 0, 0, err
		}
		if !more {
			break
		}
	}
	// A statement that changes no rows leaves SQLite's count at the last one's.
	if sqlitelib.Xsqlite3_total_changes64(data.tls, data.handle) != changes {
		changed = sqlitelib.Xsqlite3_changes64(data.tls, data.handle)
	}
	row = sqlitelib.Xsqlite3_last_insert_rowid(data.tls, data.handle)
	if does.inserts == 0 || row == before && !sameAgain {
		row = 0
	}
	if row == 0 {
		// SQL's own last_insert_rowid() goes on saying the last new row's, as SQLite has it.
		sqlitelib.Xsqlite3_set_last_insert_rowid(data.tls, data.handle, last)
	}
	return changed, row, nil
}
