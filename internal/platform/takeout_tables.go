package platform

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"path"
	"strconv"
	"strings"

	"leafen.org/leafen/internal/csvcell"
	"leafen.org/leafen/internal/datafiles"
	"modernc.org/sqlite"
	sqlitelib "modernc.org/sqlite/lib"
)

// An app's tables as CSV files: every row of each with its columns' names
// above, in the order the table has them. A cell says what the value is as
// far as CSV can: no value is an empty cell and an empty text a quoted one, a
// whole number has all its digits, bytes are base64 after "base64:", and a
// text a spreadsheet would run as a formula has a "'" before it, as in every
// CSV file of Leafen's. data.sqlite beside them has each value as it is.

// csvOut writes a CSV file.
type csvOut struct {
	into *bufio.Writer
	// bytes is what was written, and cells how many cells the line has so far.
	bytes int64
	cells int
	// alone says the line's one cell has no value: a line of nothing is none to who reads it.
	alone bool
}

func (out *csvOut) write(text string) {
	// A failed write stays failed: end says it.
	count, _ := out.into.WriteString(text)
	out.bytes += int64(count)
}

// begin writes the mark a spreadsheet knows UTF-8 by.
func (out *csvOut) begin() error {
	out.write(csvcell.Mark)
	return nil
}

func (out *csvOut) header(names ...string) {
	for _, name := range names {
		out.text(name)
	}
	_ = out.end()
}

func (out *csvOut) cell(written string) {
	if out.cells > 0 {
		out.write(",")
	}
	out.alone = out.cells == 0 && written == ""
	out.cells++
	out.write(written)
}

// text writes a text, quoted where it needs to be.
func (out *csvOut) text(text string) {
	text = csvcell.Text(strings.ToValidUTF8(text, "\uFFFD"))
	if text == "" || text == `\.` || strings.ContainsAny(text, "\",\r\n") || text[0] == ' ' || text[len(text)-1] == ' ' {
		text = `"` + strings.ReplaceAll(text, `"`, `""`) + `"`
	}
	out.cell(text)
}

// known writes a text of a list of Leafen's own, where an empty one is no value.
func (out *csvOut) known(text string) {
	if text == "" {
		out.cell("")
		return
	}
	out.text(text)
}

func (out *csvOut) number(number int64) { out.cell(strconv.FormatInt(number, 10)) }

// value writes a value as SQLite keeps it.
func (out *csvOut) value(value any) {
	switch value := value.(type) {
	case nil:
		out.cell("")
	case int64:
		out.number(value)
	case float64:
		out.cell(realCell(value))
	case []byte:
		out.cell("base64:" + base64.StdEncoding.EncodeToString(value))
	case string:
		out.text(value)
	default:
		out.text(fmt.Sprint(value))
	}
}

// realCell is a number with a fraction as it reads back to the same: a whole
// one keeps its ".0", by which it is told from an integer.
func realCell(value float64) string {
	if math.IsInf(value, 0) || math.IsNaN(value) {
		return csvcell.Text(strconv.FormatFloat(value, 'g', -1, 64))
	}
	written := strconv.FormatFloat(value, 'g', -1, 64)
	if !strings.ContainsAny(written, ".e") {
		written += ".0"
	}
	return written
}

// end ends a line.
func (out *csvOut) end() error {
	if out.alone {
		out.write(`""`)
	}
	out.cells, out.alone = 0, false
	out.write("\n")
	_, err := out.into.Write(nil)
	return err
}

// readNames reads a query of one column of names.
func readNames(ctx context.Context, db interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// maxTakenValue bounds a value read of the copy, above what an app's own SQL
// may ever have put there (maxValueBytes): a column the app has computed as it
// is read can't take the server's memory.
const maxTakenValue = 64 << 20

// putTables puts each of the app's tables in as a CSV file, tables/<name>.csv:
// the ordinary ones and those of full-text search and R-trees, without what
// SQLite and those keep for themselves. Views hold nothing of their own.
func (work *takeoutWork) putTables(ctx context.Context, data string) error {
	db, err := datafiles.OpenDatabase("file:" + data + "?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	for _, limit := range [][2]int{{sqlitelib.SQLITE_LIMIT_ATTACHED, 0}, {sqlitelib.SQLITE_LIMIT_LENGTH, maxTakenValue}} {
		if _, err := sqlite.Limit(conn, limit[0], limit[1]); err != nil {
			return err
		}
	}
	names, err := readNames(ctx, conn, `SELECT name FROM pragma_table_list WHERE schema = 'main' AND type IN ('table', 'virtual')
		AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, name := range names {
		as := "tables/" + fileNameOf(name, ".csv", taken)
		rows, err := work.putTable(ctx, conn, name, as)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, errTakeoutDisk) {
				return errors.Join(ctx.Err(), err)
			}
			// One that doesn't read — a search table whose content is gone — is
			// named, and the rest goes on: data.sqlite has what there is.
			work.missed = append(work.missed, as)
			continue
		}
		work.made.Tables, work.made.Rows = work.made.Tables+1, work.made.Rows+rows
	}
	return nil
}

// putTable puts one table in, and answers how many rows it has.
func (work *takeoutWork) putTable(ctx context.Context, conn *sql.Conn, name, as string) (count int64, err error) {
	// What a table keeps to itself (hidden 1: a search table's rank) isn't a column of it.
	columns, err := readNames(ctx, conn, `SELECT name FROM pragma_table_xinfo(?) WHERE hidden <> 1 ORDER BY cid`, name)
	if err != nil {
		return 0, err
	}
	if len(columns) == 0 {
		return 0, errors.New("the table has no columns to read")
	}
	// With "+" a value comes as it is kept: by its name alone, the driver
	// reads a column declared as a date or a boolean as one.
	selected := make([]string, len(columns))
	for at, column := range columns {
		selected[at] = "+" + quotedName(column)
	}
	return count, work.parts.spooled(as, func(out *csvOut) error {
		rows, err := conn.QueryContext(ctx, `SELECT `+strings.Join(selected, ", ")+` FROM `+quotedName(name))
		if err != nil {
			return err
		}
		defer rows.Close()
		out.header(columns...)
		values, into, seen := make([]any, len(columns)), make([]any, len(columns)), make([]takenColumn, len(columns))
		for at := range values {
			into[at] = &values[at]
		}
		for rows.Next() {
			if err := rows.Scan(into...); err != nil {
				return err
			}
			before := out.bytes
			for at, value := range values {
				if text, ok := value.(string); ok {
					work.people.named(text)
					work.people.alone(&seen[at], text)
				}
				out.value(value)
			}
			if err := out.end(); err != nil {
				return err
			}
			work.did(out.bytes - before)
			count++
		}
		work.people.read(seen)
		return rows.Err()
	})
}

// fileNameOf is a name as a file has it on any computer, another than those
// taken before whatever their case.
func fileNameOf(name, ending string, taken map[string]bool) string {
	plain := strings.TrimRight(strings.Map(func(letter rune) rune {
		if letter < ' ' || letter == 0x7f || strings.ContainsRune(`/\:*?"<>|`, letter) {
			return '_'
		}
		return letter
	}, strings.ToValidUTF8(name, "_")), " .")
	if letters := []rune(plain); len(letters) > 100 {
		plain = string(letters[:100])
	}
	// The names Windows keeps for its devices, with an ending or without.
	switch first, _, _ := strings.Cut(strings.ToUpper(plain), "."); {
	case plain == "", first == "CON", first == "PRN", first == "AUX", first == "NUL",
		len(first) == 4 && (strings.HasPrefix(first, "COM") || strings.HasPrefix(first, "LPT")) && first[3] >= '0' && first[3] <= '9':
		plain = "_" + plain
	}
	file := plain + ending
	for count := 1; taken[strings.ToLower(file)]; count++ {
		file = fmt.Sprintf("%s (%d)%s", plain, count, ending)
	}
	taken[strings.ToLower(file)] = true
	return path.Clean(file)
}
