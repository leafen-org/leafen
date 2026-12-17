package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A statement of a turn's results carries at most
// databaseQueryResultsBatchBytes of them, or databaseQueryResultsBatchRows
// rows, and a row past either begins the next: a turn may hold 64 MiB of
// computed text (databaseQueryTurnComputedBytes), and its results in one
// statement were held again whole as their list, as the statement's
// parameter and as the database read it, all at once.
const (
	databaseQueryResultsBatchBytes = 4 << 20
	databaseQueryResultsBatchRows  = 500
)

// storeDatabaseQueryResults keeps a turn's evaluated rows for its job in as
// few statements as their size allows, a row evaluated again replacing its
// result: a statement a row held the write for each of a job's rows
// (2026-12-14: a sort of 4,000 rows by a rollup wrote its results 4,000
// statements apart, a tenth of all it ran).
func storeDatabaseQueryResults(app core.App, jobID string, rows []databaseQueryEvaluatedRow) error {
	batch := bytes.Buffer{}
	count := 0
	write := func() error {
		if count == 0 {
			return nil
		}
		batch.WriteByte(']')
		_, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_database_query_results}} ([[job_id]], [[row_id]], [[sort_key]], [[row_json]])
			SELECT {:jobId}, json_extract([[result]].[[value]], '$.rowId'), json_extract([[result]].[[value]], '$.sortKey'),
				json_extract([[result]].[[value]], '$.rowJson')
			FROM json_each({:results}) AS [[result]] WHERE true
			ON CONFLICT ([[job_id]], [[row_id]]) DO UPDATE SET
				[[sort_key]] = excluded.[[sort_key]], [[row_json]] = excluded.[[row_json]]
		`).Bind(dbx.Params{"jobId": jobID, "results": batch.String()}).Execute()
		batch.Reset()
		count = 0
		return err
	}
	for _, row := range rows {
		encoded, err := json.Marshal(row.Row)
		if err != nil {
			return err
		}
		result, err := json.Marshal(struct {
			RowID   string `json:"rowId"`
			SortKey string `json:"sortKey"`
			RowJSON string `json:"rowJson"`
		}{row.Row.ID, row.SortKey, string(encoded)})
		if err != nil {
			return err
		}
		if count > 0 && (count >= databaseQueryResultsBatchRows || batch.Len()+len(result) >= databaseQueryResultsBatchBytes) {
			if err := write(); err != nil {
				return err
			}
		}
		if count == 0 {
			batch.WriteByte('[')
		} else {
			batch.WriteByte(',')
		}
		batch.Write(result)
		count++
	}
	return write()
}
