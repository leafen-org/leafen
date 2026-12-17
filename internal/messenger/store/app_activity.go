package store

import (
	"context"
)

// stepFunctionOutcomes keeps why an app's step failed, beside when it ended,
// for its app's activity (apps.activities.list), and finds an app's steps by
// the app.
const stepFunctionOutcomes = `
ALTER TABLE function_runs ADD COLUMN error TEXT NOT NULL DEFAULT '';
CREATE INDEX function_runs_app ON function_runs(app, started_at);
`

// FunctionRunFailed notes why an app couldn't do its step.
func (w *Writer) FunctionRunFailed(id, why string) error {
	_, err := w.exec(`UPDATE function_runs SET error = ? WHERE id = ?`, why, id)
	return err
}

// FunctionOutcome is one step an app was asked to do and how it went.
type FunctionOutcome struct {
	FunctionRun
	Error string
}

// FunctionRunsOf are the steps an app was asked to do between two times
// (Unix seconds, 0 for no end), the newest first, at most most.
func (store *Store) FunctionRunsOf(ctx context.Context, app string, from, to int64, most int) ([]FunctionOutcome, error) {
	if to == 0 {
		to = 1 << 62
	}
	rows, err := store.db.QueryContext(ctx, `SELECT id, run, step, app, callback, inputs, started_at, ifnull(ended_at, 0), error FROM function_runs
		WHERE app = ? AND started_at >= ? AND started_at <= ? ORDER BY started_at DESC, id DESC LIMIT ?`, app, from, to, most)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []FunctionOutcome{}
	for rows.Next() {
		one := FunctionOutcome{}
		if err := rows.Scan(&one.ID, &one.Run, &one.Step, &one.App, &one.Callback, &one.Inputs, &one.StartedAt, &one.EndedAt, &one.Error); err != nil {
			return nil, err
		}
		list = append(list, one)
	}
	return list, rows.Err()
}
