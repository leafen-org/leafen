package app

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The history a moved workspace sends is written as it is read, a row at a
// time, and the long columns a checkpoint or an event keeps a piece at a
// time: a checkpoint keeps a whole page several times over, and with four of
// them read together and each line made whole, the history of a page that once
// held 28,000 paragraphs took 100 to 110 MB of the sending server's memory
// (2026-12-21). What is held here is a row's short columns and a piece of its
// long ones, whatever the page; the file is the same to the byte.

const (
	// workspaceMoveHistoryShortBytes is the longest kept column that comes
	// with its row; a longer one is read a piece at a time.
	workspaceMoveHistoryShortBytes = 16 << 10
	// workspaceMoveHistoryPieceBytes is a piece's length, a multiple of
	// three, so that the pieces' base64 follows on.
	workspaceMoveHistoryPieceBytes = 192 << 10
)

// workspaceMoveHistoryWriter writes the lines of a history file.
type workspaceMoveHistoryWriter struct {
	out *bufio.Writer
	// encoded is where a piece's base64 is made.
	encoded []byte
}

// line writes a line that holds no kept column.
func (writer *workspaceMoveHistoryWriter) line(line workspaceMoveHistoryLine) error {
	encoded, err := json.Marshal(line)
	if err != nil {
		return err
	}
	if _, err := writer.out.Write(encoded); err != nil {
		return err
	}
	return writer.out.WriteByte('\n')
}

// eachWorkspaceMoveHistoryRow gives a query's rows one at a time.
func eachWorkspaceMoveHistoryRow[T any](query *dbx.Query, take func(*T) error) error {
	rows, err := query.Rows()
	if err != nil {
		return err
	}
	for rows.Next() {
		row := new(T)
		err := rows.ScanStruct(row)
		if err == nil {
			err = take(row)
		}
		if err != nil {
			return errors.Join(err, rows.Close())
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

// workspaceMoveHistoryKept is a table of a page's history whose rows, one a
// version, keep columns as stored, deflated or not, each a member of its
// line: the columns and their members in the line's order.
type workspaceMoveHistoryKept struct {
	table, member string
	kind          bool
	columns       [][2]string
}

var (
	workspaceMoveHistoryCheckpoints = workspaceMoveHistoryKept{
		table: "leafen_page_history_checkpoints", member: "checkpoint",
		columns: [][2]string{{"page_json", "pageJson"}, {"blocks_json", "blocksJson"}, {"structural_state", "structuralState"},
			{"collaboration_state", "collaborationState"}, {"databases_json", "databasesJson"}},
	}
	workspaceMoveHistoryEvents = workspaceMoveHistoryKept{
		table: "leafen_page_history_events", member: "event", kind: true,
		columns: [][2]string{{"payload", "payload"}},
	}
)

// write writes a line for each of the page's rows of the table from a
// version on, as json.Marshal would write its workspaceMoveHistoryLine.
func (kept workspaceMoveHistoryKept) write(app core.App, page string, from int, writer *workspaceMoveHistoryWriter) error {
	columns := "[[version_cursor]], [[created_at]]"
	if kept.kind {
		columns += ", [[kind]]"
	} else {
		columns += ", ''"
	}
	for _, column := range kept.columns {
		name := "[[" + column[0] + "]]"
		// A value's length is told without reading it.
		columns += ", octet_length(" + name + "), CASE WHEN octet_length(" + name + ") <= {:short} THEN CAST(" + name + " AS BLOB) END"
	}
	rows, err := app.DB().NewQuery("SELECT " + columns + " FROM {{" + kept.table + `}}
		WHERE [[page_id]] = {:page} AND [[version_cursor]] >= {:from} ORDER BY [[version_cursor]]`).
		Bind(dbx.Params{"page": page, "from": from, "short": workspaceMoveHistoryShortBytes}).Rows() // one connection: in its reader's snapshot (writeWorkspaceMovePageHistory), a long column's pieces read beside its row
	if err != nil {
		return err
	}
	for rows.Next() {
		if err := kept.row(app, page, rows, writer); err != nil {
			return errors.Join(err, rows.Close())
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

func (kept workspaceMoveHistoryKept) row(app core.App, page string, rows *dbx.Rows, writer *workspaceMoveHistoryWriter) error {
	var cursor, created int64
	kind := ""
	lengths, short := make([]int64, len(kept.columns)), make([][]byte, len(kept.columns))
	into := []any{&cursor, &created, &kind}
	for index := range kept.columns {
		into = append(into, &lengths[index], &short[index])
	}
	if err := rows.Scan(into...); err != nil {
		return err
	}
	head := `{"` + kept.member + `":{"versionCursor":` + strconv.FormatInt(cursor, 10)
	if kept.kind {
		encoded, err := json.Marshal(kind)
		if err != nil {
			return err
		}
		head += `,"kind":` + string(encoded)
	}
	// What the buffered writer couldn't write, it says when next asked.
	_, _ = writer.out.WriteString(head)
	for index, column := range kept.columns {
		_, _ = writer.out.WriteString(`,"` + column[1] + `":"`)
		err := writer.piece(short[index])
		if lengths[index] > workspaceMoveHistoryShortBytes {
			err = kept.pieces(app, page, column[0], cursor, lengths[index], writer)
		}
		if err != nil {
			return err
		}
		_ = writer.out.WriteByte('"')
	}
	_, err := writer.out.WriteString(`,"createdAt":` + strconv.FormatInt(created, 10) + "}}\n")
	return err
}

// pieces writes a long column's bytes a piece at a time: the statement holds
// the value once while it gives its pieces, and this server a piece of it.
func (kept workspaceMoveHistoryKept) pieces(
	app core.App, page, column string, cursor, length int64, writer *workspaceMoveHistoryWriter,
) error {
	rows, err := app.DB().NewQuery(`
		WITH RECURSIVE [[pieces]]([[at]]) AS (
			SELECT 1 UNION ALL SELECT [[at]] + {:piece} FROM [[pieces]] WHERE [[at]] + {:piece} <= {:length}
		)
		SELECT [[at]], substr((SELECT CAST([[` + column + `]] AS BLOB) FROM {{` + kept.table + `}}
			WHERE [[page_id]] = {:page} AND [[version_cursor]] = {:cursor}), [[at]], {:piece}) FROM [[pieces]]
	`).Bind(dbx.Params{"page": page, "cursor": cursor, "length": length, "piece": workspaceMoveHistoryPieceBytes}).Rows()
	if err != nil {
		return err
	}
	written := int64(0)
	for rows.Next() {
		var at int64
		var piece []byte
		err := rows.Scan(&at, &piece)
		if err == nil && at != written+1 {
			err = errors.New("a kept column's pieces came out of their order")
		}
		if err == nil {
			err = writer.piece(piece)
		}
		if err != nil {
			return errors.Join(err, rows.Close())
		}
		written += int64(len(piece))
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	if written != length {
		return errors.New("a kept column wasn't read to its end")
	}
	return nil
}

// piece writes bytes as base64.
func (writer *workspaceMoveHistoryWriter) piece(piece []byte) error {
	writer.encoded = base64.StdEncoding.AppendEncode(writer.encoded[:0], piece)
	_, err := writer.out.Write(writer.encoded)
	return err
}
