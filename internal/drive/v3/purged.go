package v3

import (
	"context"
	"database/sql"
	"strings"
)

// A file deleted for good is kept 25 days whole (purgeOne, restoreIDs): the
// file with its permissions, versions and comments in tables of their own,
// and the rest that is the file's — its approvals, what each person keeps
// about it, who viewed it, who asks for access, who signs it, what people were
// told, the workspaces it is in, its labels — as the rows they were, each a
// JSON object (purged_rows), bytes in it as hex digits. A column added to one of
// these tables later is in the next row kept, and at its default in one
// kept before.

// keptTable is a table whose rows are a file's: file is the file's ID in a
// row t, of those of the files listed where says, and back is what must
// still be there for a row r to go back.
type keptTable struct {
	name, file, where, back string
}

// keptWith are the tables kept with a file, one whose rows others name
// before those. What the server makes again by itself (the text read for the
// search) and what is of the moment (an editor's lock and access) isn't kept.
var keptWith = []keptTable{
	{name: "file_user_state", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "file_views", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "file_views_hidden", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "comment_levels", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "edit_levels", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "approvals", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "approval_reviewers", file: "(SELECT a.file_id FROM approvals a WHERE a.id = t.approval_id)",
		where: "t.approval_id IN (SELECT a.id FROM json_each(?) j JOIN approvals a ON a.file_id = j.value)"},
	{name: "approval_log", file: "(SELECT a.file_id FROM approvals a WHERE a.id = t.approval_id)",
		where: "t.approval_id IN (SELECT a.id FROM json_each(?) j JOIN approvals a ON a.file_id = j.value)"},
	{name: "signature_places", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "signature_requests", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "signature_signers", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "signature_log", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "access_proposals", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "notifications", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "workspace_items", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))",
		back: "EXISTS (SELECT 1 FROM workspaces w WHERE w.id = json_extract(r.kept, '$.workspace_id'))"},
	// A label deleted meanwhile is gone from the file too.
	{name: "file_labels", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))", back: labelThere},
	{name: "file_label_values", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))", back: labelThere},
	// Whom an app lets see its file, and who sent it.
	{name: "place_viewers", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
	{name: "place_files", file: "t.file_id", where: "t.file_id IN (SELECT value FROM json_each(?))"},
}

const labelThere = "EXISTS (SELECT 1 FROM labels l WHERE l.id = json_extract(r.kept, '$.label_id'))"

// keepRows keeps what is these files' beside the files, before they go.
func keepRows(ctx context.Context, q querier, ids []string) error {
	asked := listed(ids)
	for _, table := range keptWith {
		row, err := rowAsJSON(ctx, q, table.name)
		if err != nil {
			return err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO purged_rows (file_id, source, kept) SELECT `+table.file+`, '`+table.name+`', `+row+
			` FROM `+table.name+` t WHERE `+table.where, asked); err != nil {
			return err
		}
	}
	return nil
}

// rowAsJSON is the SQL of a row t of a table as a JSON object. JSON holds no
// bytes: a column of them is their hex digits.
func rowAsJSON(ctx context.Context, q querier, table string) (string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, type FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var pairs []string
	for rows.Next() {
		var column, kind string
		if err := rows.Scan(&column, &kind); err != nil {
			return "", err
		}
		value := "t." + column
		if kind == bytesColumn {
			value = "CASE WHEN " + value + " IS NOT NULL THEN hex(" + value + ") END"
		}
		pairs = append(pairs, "'"+column+"', "+value)
	}
	return `json_object(` + strings.Join(pairs, ", ") + `)`, rows.Err()
}

// bytesColumn is the type of a column that holds bytes.
const bytesColumn = "BLOB"

// stayed lets go of what keepRows kept of files that stayed after all.
func stayed(ctx context.Context, q querier, ids []string) error {
	_, err := q.ExecContext(ctx, `DELETE FROM purged_rows WHERE file_id IN (SELECT f.id FROM json_each(?) j JOIN files f ON f.id = j.value)`, listed(ids))
	return err
}

// putBackRows puts back what was kept beside files that are back.
func putBackRows(ctx context.Context, q querier, ids []string) error {
	asked := listed(ids)
	for _, table := range keptWith {
		columns, values, err := rowColumns(ctx, q, table.name)
		if err != nil {
			return err
		}
		back := ""
		if table.back != "" {
			back = " AND " + table.back
		}
		if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO `+table.name+` (`+columns+`) SELECT `+values+` FROM purged_rows r
			WHERE r.source = '`+table.name+`' AND r.file_id IN (SELECT value FROM json_each(?))`+back+` ORDER BY r.seq`, asked); err != nil {
			return err
		}
	}
	_, err := q.ExecContext(ctx, `DELETE FROM purged_rows WHERE file_id IN (SELECT value FROM json_each(?))`, asked)
	return err
}

// rowColumns are a table's columns, and what each is in a row r kept.
func rowColumns(ctx context.Context, q querier, table string) (string, string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name, type, "notnull", dflt_value FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return "", "", err
	}
	defer rows.Close()
	var columns, values []string
	for rows.Next() {
		var column, kind string
		var must bool
		var standard sql.NullString
		if err := rows.Scan(&column, &kind, &must, &standard); err != nil {
			return "", "", err
		}
		value := `json_extract(r.kept, '$.` + column + `')`
		if kind == bytesColumn {
			value = `unhex(` + value + `)`
		}
		if must && standard.Valid {
			value = `COALESCE(` + value + `, ` + standard.String + `)`
		}
		columns, values = append(columns, column), append(values, value)
	}
	return strings.Join(columns, ", "), strings.Join(values, ", "), rows.Err()
}
