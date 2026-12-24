package platform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"modernc.org/libc"
	sqlitelib "modernc.org/sqlite/lib"
)

// The rows an app's statement reads, as its worker is given them (appsql.go
// has what each of SQLite's values is in JSON).

// answerRoom is what is left of a call's answer, for all its statements read.
type answerRoom struct{ rows, bytes int }

// read reads a statement's rows, within what is left of the call's answer.
func (data *appData) read(ctx context.Context, compiled uintptr, room *answerRoom) ([]byte, error) {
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
	for row := 0; ; row++ {
		more, err := data.next(ctx, compiled)
		if err != nil {
			return nil, err
		}
		if !more {
			break
		}
		if room.rows--; room.rows < 0 {
			return nil, failure(failedSize, "the query reads more than %d rows: ask for fewer (LIMIT)", maxResultRows)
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
			room.bytes -= 8
			if kind == sqlitelib.SQLITE_TEXT || kind == sqlitelib.SQLITE_BLOB {
				room.bytes -= int(sqlitelib.Xsqlite3_column_bytes(data.tls, compiled, int32(index)))
			}
			if room.bytes < 0 {
				return nil, failure(failedSize, "the query reads more than %d KB", maxResultBytes>>10)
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
