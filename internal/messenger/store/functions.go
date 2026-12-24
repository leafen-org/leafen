package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// stepFunctions keeps the steps apps are doing in people's workflows, and
// the tokens made for one such step alone.
const stepFunctions = `
CREATE TABLE function_runs (
	id TEXT PRIMARY KEY,
	run TEXT NOT NULL REFERENCES workflow_runs(id) ON DELETE CASCADE,
	step TEXT NOT NULL,
	app TEXT NOT NULL,
	callback TEXT NOT NULL,
	inputs TEXT NOT NULL DEFAULT '{}',
	started_at INTEGER NOT NULL,
	ended_at INTEGER
) STRICT;
CREATE INDEX function_runs_run ON function_runs(run);
ALTER TABLE tokens ADD COLUMN function_run TEXT;
`

// FunctionRun is a step of a workflow's run an app is doing.
type FunctionRun struct {
	ID, Run, Step, App, Callback string
	// Inputs are what it was told, as JSON.
	Inputs    string
	StartedAt int64
	EndedAt   int64
}

// AddFunctionRun notes one as its app is told of it, at a moment, which its
// app's activity keeps to the microsecond.
func (w *Writer) AddFunctionRun(one FunctionRun, at time.Time) error {
	_, err := w.exec(`INSERT INTO function_runs (id, run, step, app, callback, inputs, started_at, started_us) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		one.ID, one.Run, one.Step, one.App, one.Callback, one.Inputs, at.Unix(), at.UnixMicro())
	return err
}

// EndFunctionRun notes its app is done with it; its tokens end too.
func (w *Writer) EndFunctionRun(id string, at time.Time) error {
	if _, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE function_run = ? AND revoked_at IS NULL`, at.Unix(), id); err != nil {
		return err
	}
	_, err := w.exec(`UPDATE function_runs SET ended_at = ?, ended_us = ? WHERE id = ? AND ended_at IS NULL`, at.Unix(), at.UnixMicro(), id)
	return err
}

// FunctionRunByID is one, ErrNotFound for none.
func (store *Store) FunctionRunByID(ctx context.Context, id string) (FunctionRun, error) {
	one := FunctionRun{}
	err := store.db.QueryRowContext(ctx, `SELECT id, run, step, app, callback, inputs, started_at, ifnull(ended_at, 0) FROM function_runs WHERE id = ?`, id).
		Scan(&one.ID, &one.Run, &one.Step, &one.App, &one.Callback, &one.Inputs, &one.StartedAt, &one.EndedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// FunctionRunOf is the step of a run an app was last asked to do and
// hasn't done, ErrNotFound for none.
func (store *Store) FunctionRunOf(ctx context.Context, run, step string) (FunctionRun, error) {
	one := FunctionRun{}
	err := store.db.QueryRowContext(ctx, `SELECT id, run, step, app, callback, inputs, started_at, ifnull(ended_at, 0) FROM function_runs
		WHERE run = ? AND step = ? AND ended_at IS NULL ORDER BY started_at DESC LIMIT 1`, run, step).
		Scan(&one.ID, &one.Run, &one.Step, &one.App, &one.Callback, &one.Inputs, &one.StartedAt, &one.EndedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// stepWritesByIndex has what the writes look for found by an index: the
// activity about a key, a step's tokens, and what one brought over did.
const stepWritesByIndex = `
CREATE INDEX activity_by_key ON activity(key) WHERE key != '';
CREATE INDEX tokens_function_run ON tokens(function_run) WHERE function_run IS NOT NULL;
CREATE INDEX tokens_function_expires ON tokens(expires_at) WHERE function_run IS NOT NULL;
CREATE INDEX messages_edited_by ON messages(edited_by) WHERE edited_by IS NOT NULL;
CREATE INDEX file_shares_shared_by ON file_shares(shared_by) WHERE shared_by IS NOT NULL;
CREATE INDEX conversations_created_by ON conversations(created_by) WHERE created_by IS NOT NULL;
CREATE INDEX dm_pairs_low ON dm_pairs(low);
CREATE INDEX dm_pairs_high ON dm_pairs(high);
`

// ForgetStepTokens lets go of the tokens apps' steps were given that ran
// out before a time, at most most of them.
func (w *Writer) ForgetStepTokens(before time.Time, most int) (int, error) {
	result, err := w.exec(`DELETE FROM tokens WHERE hash IN (SELECT hash FROM tokens WHERE function_run IS NOT NULL AND expires_at < ? LIMIT ?)`, before.Unix(), most)
	if err != nil {
		return 0, err
	}
	gone, _ := result.RowsAffected()
	return int(gone), nil
}
