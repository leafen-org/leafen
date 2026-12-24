package app

import (
	"encoding/json"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A SQL query's snapshot holds each value as it is compared
// (databaseSQLComposed), and a value kept otherwise — a name with the 李 of
// Korean documents (U+F9E1), which compares as the 李 typed today (U+674E),
// or one kept in Hangul's parts — beside it, as kept. A result that is one
// of the snapshot's values goes out as the value is kept, as fetch gives it,
// so an agent that writes back what it read changes nothing it didn't mean
// to. One the query made of values — a part of one, several joined — goes out
// as it was made, and so does a value that rows keep in more than one way,
// since a result doesn't say which row it is from.

// databaseSQLStagedCells ends a staged row that keeps any value otherwise than
// it is compared: after its cells, each as it is compared and in the columns'
// order, those as they are kept, by their place.
type databaseSQLStagedCells struct {
	Kept map[string]json.RawMessage `json:"kept"`
}

// databaseSQLStagedKeptSQL is true of a staged row that keeps any value
// otherwise than it is compared: its JSON ends in an object in an object.
const databaseSQLStagedKeptSQL = `substr(CAST([[row_json]] AS BLOB), -3) = CAST('}}]' AS BLOB)`

// databaseSQLStagedJSON is a row's cells as the snapshot stages them, each
// sign written as itself: SQL reads a list's or an object's cell as its JSON
// text, where an address's & or a tag's < written as an escape would be
// found by no LIKE, = or instr that asks for it.
func databaseSQLStagedJSON(cells []any) ([]byte, error) {
	staged := make([]any, len(cells), len(cells)+1)
	kept := map[string]json.RawMessage{}
	for index, cell := range cells {
		staged[index] = cell
		switch cell.(type) {
		case nil, bool, int, int64, float64:
			continue
		}
		encoded, err := mcpFetchJSON(cell)
		if err != nil {
			return nil, err
		}
		if comparedText(encoded) == encoded {
			staged[index] = json.RawMessage(encoded)
			continue
		}
		staged[index], kept[strconv.Itoa(index)] = databaseSQLComposed(cell), json.RawMessage(encoded)
	}
	if len(kept) > 0 {
		staged = append(staged, databaseSQLStagedCells{Kept: kept})
	}
	encoded, err := mcpFetchJSON(staged)
	return []byte(encoded), err
}

// databaseSQLKeptValues are the snapshot's values kept otherwise than they
// are compared, by how they are compared.
type databaseSQLKeptValues map[string]string

// of is a result as its value is kept.
func (kept databaseSQLKeptValues) of(result any) any {
	if text, ok := result.(string); ok {
		if value, found := kept[text]; found {
			return value
		}
	}
	return result
}

// loadDatabaseSQLKeptValues reads them from a query's snapshot; none, when no
// row keeps any, without reading its rows.
func loadDatabaseSQLKeptValues(app core.App, jobID string) (databaseSQLKeptValues, error) {
	kept := databaseSQLKeptValues{}
	otherwise := func(compared, value string) {
		if known, found := kept[compared]; found && known != value {
			value = compared
		}
		kept[compared] = value
	}
	if err := eachDatabaseSQLStagedValue(app, jobID, databaseSQLStagedKeptSQL, otherwise); err != nil || len(kept) == 0 {
		return nil, err
	}
	// One some row keeps as it is compared is kept in two ways.
	return kept, eachDatabaseSQLStagedValue(app, jobID, "NOT "+databaseSQLStagedKeptSQL, func(compared, value string) {
		if _, found := kept[compared]; found {
			otherwise(compared, value)
		}
	})
}

// eachDatabaseSQLStagedValue visits each text of the staged rows that match,
// as it is compared and as it is kept: a cell's, a list cell's as SQL reads
// the list whole, and each text in it, as json_each gives them.
func eachDatabaseSQLStagedValue(app core.App, jobID, match string, visit func(compared, value string)) error {
	rows, err := app.DB().NewQuery(`
		SELECT [[row_json]] FROM {{leafen_database_sql_query_rows}} WHERE [[job_id]] = {:jobId} AND ` + match).
		Bind(dbx.Params{"jobId": jobID}).Rows()
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		row := ""
		if err := rows.Scan(&row); err != nil {
			return err
		}
		cells, held := []json.RawMessage{}, databaseSQLStagedCells{}
		if err := json.Unmarshal([]byte(row), &cells); err != nil {
			return err
		}
		if last := len(cells) - 1; last >= 0 && match == databaseSQLStagedKeptSQL && json.Unmarshal(cells[last], &held) == nil && held.Kept != nil {
			cells = cells[:last]
		}
		for index, cell := range cells {
			value, otherwise := held.Kept[strconv.Itoa(index)]
			if !otherwise {
				value = cell
			}
			visitDatabaseSQLStagedTexts(cell, value, visit)
		}
	}
	return rows.Err()
}

// visitDatabaseSQLStagedTexts visits a staged value's texts, compared and
// value being the same JSON but for how its texts are spelled.
func visitDatabaseSQLStagedTexts(compared, value json.RawMessage, visit func(compared, value string)) {
	if len(compared) == 0 {
		return
	}
	switch compared[0] {
	case '"':
		var one, other string
		if json.Unmarshal(compared, &one) == nil && json.Unmarshal(value, &other) == nil {
			visit(one, other)
		}
	case '[':
		visit(string(compared), string(value))
		ones, others := []json.RawMessage{}, []json.RawMessage{}
		if json.Unmarshal(compared, &ones) == nil && json.Unmarshal(value, &others) == nil && len(ones) == len(others) {
			for index := range ones {
				visitDatabaseSQLStagedTexts(ones[index], others[index], visit)
			}
		}
	case '{':
		visit(string(compared), string(value))
		ones, others := map[string]json.RawMessage{}, map[string]json.RawMessage{}
		if json.Unmarshal(compared, &ones) == nil && json.Unmarshal(value, &others) == nil {
			for key := range ones {
				if other, found := others[key]; found {
					visitDatabaseSQLStagedTexts(ones[key], other, visit)
				}
			}
		}
	}
}
