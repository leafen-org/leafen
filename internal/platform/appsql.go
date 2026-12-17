package platform

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"modernc.org/libc"
	sqlitelib "modernc.org/sqlite/lib"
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

// sqlRequest is what a worker sends leafen_sql: one statement and its
// values, and whether it reads rows (query) or changes them (exec).
type sqlRequest struct {
	SQL  string            `json:"sql"`
	Args []json.RawMessage `json:"args"`
	Kind string            `json:"kind"`
}

// errDataBusy is a call that waited for its app's data past its time.
var errDataBusy = errors.New("the app's data is busy: another of its calls is using it")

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

// run answers a worker's leafen_sql call: its statement, in a transaction of
// the platform's, within statementLimit once its turn at the app's data comes.
func (data *appData) run(ctx context.Context, payload []byte) ([]byte, error) {
	return data.answer(ctx, payload, false)
}

// runReading is run for an action that only reads: a statement that would
// change the app's data is refused.
func (data *appData) runReading(ctx context.Context, payload []byte) ([]byte, error) {
	return data.answer(ctx, payload, true)
}

func (data *appData) answer(ctx context.Context, payload []byte, reading bool) ([]byte, error) {
	request := sqlRequest{}
	if err := json.Unmarshal(payload, &request); err != nil || strings.TrimSpace(request.SQL) == "" {
		return nil, errors.New(`leafen_sql takes {"sql": "…", "args": […], "kind": "query" or "exec"}`)
	}
	if request.Kind != "" && request.Kind != "query" && request.Kind != "exec" {
		return nil, errors.New(`kind must be "query" or "exec"`)
	}
	args := make([]any, len(request.Args))
	for index, raw := range request.Args {
		value, err := argument(raw)
		if err != nil {
			return nil, fmt.Errorf("args[%d] %w", index, err)
		}
		args[index] = value
	}
	if err := data.take(ctx); err != nil {
		return nil, err
	}
	defer data.give()
	limited, cancel := context.WithTimeout(ctx, statementLimit)
	defer cancel()
	answer := []byte(nil)
	err := data.conn.Raw(func(any) error {
		var asked error
		answer, asked = data.ask(limited, request.SQL, args, request.Kind == "exec", reading)
		return asked
	})
	return answer, err
}

// argument reads one of a statement's values.
func argument(raw json.RawMessage) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil && !errors.Is(err, io.EOF) {
		return nil, errors.New("doesn't read")
	}
	switch typed := value.(type) {
	case nil, string:
		return typed, nil
	case bool:
		if typed {
			return int64(1), nil
		}
		return int64(0), nil
	case json.Number:
		if !strings.ContainsAny(typed.String(), ".eE") {
			whole, err := strconv.ParseInt(typed.String(), 10, 64)
			if err != nil {
				return nil, errors.New("is past the 64 bits SQLite keeps an integer in: send it as a string")
			}
			return whole, nil
		}
		real, err := strconv.ParseFloat(typed.String(), 64)
		if err != nil || math.IsInf(real, 0) {
			return nil, errors.New("is past what a real holds")
		}
		return real, nil
	case map[string]any:
		if text, ok := typed["blob"].(string); ok && len(typed) == 1 {
			content, err := base64.StdEncoding.DecodeString(text)
			if err != nil {
				return nil, errors.New(`is a blob whose base64 doesn't read`)
			}
			return content, nil
		}
	}
	return nil, errors.New(`must be a string, a number, true, false, null or {"blob": "<base64>"}`)
}

// take waits for the caller's turn at the app's data, while ctx lasts.
func (data *appData) take(ctx context.Context) error {
	select {
	case data.turn <- struct{}{}:
		return nil
	case <-ctx.Done():
		return errDataBusy
	}
}

func (data *appData) give() { <-data.turn }

// ask runs an app's statement in a transaction of the platform's, undone
// when the statement fails or its time passes.
func (data *appData) ask(ctx context.Context, text string, args []any, changes, reading bool) ([]byte, error) {
	// A transaction a failure left open, which none should, would refuse every later one.
	if sqlitelib.Xsqlite3_get_autocommit(data.tls, data.handle) == 0 {
		_ = data.plain("ROLLBACK")
	}
	if err := data.plain("BEGIN"); err != nil {
		return nil, err
	}
	stop := interruptAfter(ctx, data.handle)
	answer, err := data.statement(ctx, text, args, changes, reading)
	// The interrupting ends before the transaction does: it must reach nothing but the app's statement.
	stop()
	if err != nil && ctx.Err() != nil {
		err = fmt.Errorf("the statement ran past %s", statementLimit)
	}
	if err == nil {
		err = data.plain("COMMIT")
	}
	if err != nil && sqlitelib.Xsqlite3_get_autocommit(data.tls, data.handle) == 0 {
		_ = data.plain("ROLLBACK")
	}
	if err != nil {
		return nil, err
	}
	return answer, nil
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

// problem is SQLite's own words for what last failed.
func (data *appData) problem() error {
	return errors.New(libc.GoString(sqlitelib.Xsqlite3_errmsg(data.tls, data.handle)))
}

// statement runs the app's one statement, held to the app's rules
// (authorize) from its compiling to its last row.
func (data *appData) statement(ctx context.Context, text string, args []any, changes, reading bool) ([]byte, error) {
	if strings.ContainsRune(text, 0) {
		return nil, errors.New("the statement holds a NUL character")
	}
	data.own = true
	defer func() { data.own = false }()
	source, err := libc.CString(text)
	if err != nil {
		return nil, err
	}
	defer libc.Xfree(data.tls, source)
	compiled, rest, err := data.compile(source)
	if err != nil {
		return nil, err
	}
	if compiled == 0 {
		return nil, errors.New("there is no statement")
	}
	defer sqlitelib.Xsqlite3_finalize(data.tls, compiled)
	if reading && sqlitelib.Xsqlite3_stmt_readonly(data.tls, compiled) == 0 {
		return nil, errors.New("the manifest says this action only reads (reads): it can't change the app's data")
	}
	// What follows the statement may only be space, comments and its semicolon.
	for end := source + uintptr(len(text)); rest < end; {
		another, after, err := data.compile(rest)
		if another != 0 {
			sqlitelib.Xsqlite3_finalize(data.tls, another)
		}
		if err != nil || another != 0 || after <= rest {
			return nil, errors.New("leafen_sql runs one statement a call")
		}
		rest = after
	}
	if err := data.bind(compiled, args); err != nil {
		return nil, err
	}
	if changes {
		return data.change(ctx, compiled)
	}
	return data.read(ctx, compiled)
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

// change runs a statement to its end and answers how many rows it changed.
func (data *appData) change(ctx context.Context, compiled uintptr) ([]byte, error) {
	before := sqlitelib.Xsqlite3_total_changes64(data.tls, data.handle)
	for {
		more, err := data.next(ctx, compiled)
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
	}
	// A statement that changes no rows leaves SQLite's count at the last one's.
	changed := int64(0)
	if sqlitelib.Xsqlite3_total_changes64(data.tls, data.handle) != before {
		changed = sqlitelib.Xsqlite3_changes64(data.tls, data.handle)
	}
	return json.Marshal(map[string]int64{"changes": changed, "lastInsertId": sqlitelib.Xsqlite3_last_insert_rowid(data.tls, data.handle)})
}

// read reads a statement's rows, within the bounds of an answer.
func (data *appData) read(ctx context.Context, compiled uintptr) ([]byte, error) {
	count := int(sqlitelib.Xsqlite3_column_count(data.tls, compiled))
	names := make([]string, count)
	for index := range names {
		names[index] = libc.GoString(sqlitelib.Xsqlite3_column_name(data.tls, compiled, int32(index)))
	}
	columns, err := json.Marshal(names)
	if err != nil {
		return nil, err
	}
	answer := bytes.Buffer{}
	answer.WriteString(`{"columns":`)
	answer.Write(columns)
	answer.WriteString(`,"rows":[`)
	size := 0
	for row := 0; ; row++ {
		more, err := data.next(ctx, compiled)
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
		if row == maxResultRows {
			return nil, fmt.Errorf("the query reads more than %d rows: ask for fewer (LIMIT)", maxResultRows)
		}
		if row > 0 {
			answer.WriteByte(',')
		}
		answer.WriteByte('[')
		for index := range count {
			if index > 0 {
				answer.WriteByte(',')
			}
			kind := sqlitelib.Xsqlite3_column_type(data.tls, compiled, int32(index))
			// Measured first, so that what is past the bound is never copied
			// (asking a number's size would make it a text).
			size += 8
			if kind == sqlitelib.SQLITE_TEXT || kind == sqlitelib.SQLITE_BLOB {
				size += int(sqlitelib.Xsqlite3_column_bytes(data.tls, compiled, int32(index)))
			}
			if size > maxResultBytes {
				return nil, fmt.Errorf("the query reads more than %d KB", maxResultBytes>>10)
			}
			if err := data.value(&answer, compiled, int32(index), kind); err != nil {
				return nil, fmt.Errorf("%s: %w", names[index], err)
			}
		}
		answer.WriteByte(']')
	}
	answer.WriteString(`]}`)
	return answer.Bytes(), nil
}

// value writes one of a row's values as JSON. libc.GoBytes is SQLite's own
// memory, which the next step takes back: what is kept of it is copied here.
func (data *appData) value(answer *bytes.Buffer, compiled uintptr, index, kind int32) error {
	switch kind {
	case sqlitelib.SQLITE_NULL:
		answer.WriteString("null")
	case sqlitelib.SQLITE_INTEGER:
		answer.WriteString(strconv.FormatInt(sqlitelib.Xsqlite3_column_int64(data.tls, compiled, index), 10))
	case sqlitelib.SQLITE_FLOAT:
		real := sqlitelib.Xsqlite3_column_double(data.tls, compiled, index)
		if math.IsInf(real, 0) || math.IsNaN(real) {
			return errors.New("the value is infinite, which JSON has no number for")
		}
		text := strconv.FormatFloat(real, 'g', -1, 64)
		if !strings.ContainsAny(text, ".e") {
			text += ".0"
		}
		answer.WriteString(text)
	case sqlitelib.SQLITE_TEXT:
		held := sqlitelib.Xsqlite3_column_text(data.tls, compiled, index)
		content := libc.GoBytes(held, int(sqlitelib.Xsqlite3_column_bytes(data.tls, compiled, index)))
		if !utf8.Valid(content) {
			return errors.New("the text isn't UTF-8: read it as bytes, CAST(… AS BLOB)")
		}
		encoded, err := json.Marshal(string(content))
		if err != nil {
			return err
		}
		answer.Write(encoded)
	case sqlitelib.SQLITE_BLOB:
		held := sqlitelib.Xsqlite3_column_blob(data.tls, compiled, index)
		content := libc.GoBytes(held, int(sqlitelib.Xsqlite3_column_bytes(data.tls, compiled, index)))
		answer.WriteString(`{"blob":"`)
		answer.WriteString(base64.StdEncoding.EncodeToString(content))
		answer.WriteString(`"}`)
	}
	return nil
}
