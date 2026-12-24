package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// What an app whose functions run on the server brings beside its manifest:
// the code it deployed, each file of its bundle by its name; the variables
// its code reads, sealed; the steps whose code was running, for a server
// started again to end those it stopped in the midst of; the step a window
// its function opened is of, which what is done in the window goes to; and
// what each run wrote on its console, in the activity the first data model
// laid out for apps (app_activity).
const stepHosted = `
CREATE TABLE hosted_files (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	code BLOB NOT NULL,
	UNIQUE (app, name)
) STRICT;
CREATE TABLE hosted_deploys (
	app TEXT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
	runtime TEXT NOT NULL,
	size INTEGER NOT NULL,
	deployed_by INTEGER REFERENCES users(pk),
	deployed_at INTEGER NOT NULL
) STRICT;
CREATE TABLE hosted_variables (
	app TEXT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	name TEXT NOT NULL,
	value TEXT NOT NULL,
	PRIMARY KEY (app, name)
) STRICT, WITHOUT ROWID;
CREATE TABLE hosted_running (
	function_run TEXT PRIMARY KEY REFERENCES function_runs(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
ALTER TABLE views ADD COLUMN function_run TEXT;
`

// HostedDeploy is an app's code as it was deployed last.
type HostedDeploy struct {
	Runtime    string
	Size       int64
	DeployedAt int64
}

// DeployHosted keeps an app's code in place of what it deployed before,
// answering whether it had deployed any.
func (w *Writer) DeployHosted(app, runtime string, files map[string][]byte, by int64, at time.Time) (bool, error) {
	before := 0
	if err := w.row(`SELECT count(*) FROM hosted_deploys WHERE app = ?`, app).Scan(&before); err != nil {
		return false, err
	}
	if _, err := w.exec(`DELETE FROM hosted_files WHERE app = ?`, app); err != nil {
		return false, err
	}
	size := int64(0)
	for name, code := range files {
		size += int64(len(code))
		if _, err := w.exec(`INSERT INTO hosted_files (app, name, code) VALUES (?, ?, ?)`, app, name, code); err != nil {
			return false, err
		}
	}
	_, err := w.exec(`INSERT INTO hosted_deploys (app, runtime, size, deployed_by, deployed_at) VALUES (?, ?, ?, nullif(?, 0), ?)
		ON CONFLICT (app) DO UPDATE SET runtime = excluded.runtime, size = excluded.size, deployed_by = excluded.deployed_by,
		deployed_at = excluded.deployed_at`, app, runtime, size, by, at.Unix())
	return before > 0, err
}

// HostedDeployOf is what an app deployed last, ErrNotFound for nothing.
func (store *Store) HostedDeployOf(ctx context.Context, app string) (HostedDeploy, error) {
	one := HostedDeploy{}
	err := store.db.QueryRowContext(ctx, `SELECT runtime, size, deployed_at FROM hosted_deploys WHERE app = ?`, app).Scan(&one.Runtime, &one.Size, &one.DeployedAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return one, err
}

// HostedFile is one file of an app's code by its name, ErrNotFound for none.
func (store *Store) HostedFile(ctx context.Context, app, name string) ([]byte, error) {
	var code []byte
	err := store.db.QueryRowContext(ctx, `SELECT code FROM hosted_files WHERE app = ? AND name = ?`, app, name).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return code, err
}

// SetHostedVariable keeps a variable of an app's code, in place of the one of
// its name.
func (w *Writer) SetHostedVariable(app, name string, value Secret) error {
	_, err := w.exec(`INSERT INTO hosted_variables (app, name, value) VALUES (?, ?, ?) ON CONFLICT (app, name) DO UPDATE SET value = excluded.value`, app, name, value)
	return err
}

// RemoveHostedVariable lets a variable go, answering whether it was there.
func (w *Writer) RemoveHostedVariable(app, name string) (bool, error) {
	result, err := w.exec(`DELETE FROM hosted_variables WHERE app = ? AND name = ?`, app, name)
	if err != nil {
		return false, err
	}
	gone, _ := result.RowsAffected()
	return gone > 0, nil
}

// HostedVariables are an app's variables by name, sealed.
func (store *Store) HostedVariables(ctx context.Context, app string) (map[string]Secret, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT name, value FROM hosted_variables WHERE app = ? ORDER BY name`, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	variables := map[string]Secret{}
	for rows.Next() {
		var name string
		var value Secret
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		variables[name] = value
	}
	return variables, rows.Err()
}

// HostedRunning notes that a step's code is to run, until HostedRan.
func (w *Writer) HostedRunning(functionRun string) error {
	_, err := w.exec(`INSERT INTO hosted_running (function_run) VALUES (?) ON CONFLICT DO NOTHING`, functionRun)
	return err
}

// HostedRan notes that a step's code is no longer running.
func (w *Writer) HostedRan(functionRun string) error {
	_, err := w.exec(`DELETE FROM hosted_running WHERE function_run = ?`, functionRun)
	return err
}

// HostedLeftRunning are the steps whose code was running as the server last
// stopped.
func (store *Store) HostedLeftRunning(ctx context.Context) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT function_run FROM hosted_running ORDER BY function_run`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	left := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		left = append(left, id)
	}
	return left, rows.Err()
}

// dropHosted lets go of the code and the variables of an app deleted.
func (w *Writer) dropHosted(app string) error {
	for _, table := range []string{"hosted_files", "hosted_deploys", "hosted_variables"} {
		if _, err := w.exec(`DELETE FROM `+table+` WHERE app = ?`, app); err != nil {
			return err
		}
	}
	return nil
}

// AppOutput is what one run of an app's code wrote on its console.
type AppOutput struct {
	// Trace is the run it is of (a workflow's run, else the press's), and
	// Component the function's ID.
	Trace, Component string
	Log              string
	// At is when it ended, in microseconds.
	At int64
}

// outputKept is how long what an app's code wrote is kept, as the rest of an
// app's activity: seven days.
const outputKept = 7 * 24 * time.Hour

// AddAppOutput keeps what a run wrote, letting go of what the app's runs
// wrote longer ago than is kept.
func (w *Writer) AddAppOutput(app string, output AppOutput) error {
	payload, err := json.Marshal(map[string]string{"log": output.Log, "trace_id": output.Trace, "component_id": output.Component})
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM app_activity WHERE app = ? AND kind = 'function_execution_output' AND created_at < ?`,
		app, output.At-outputKept.Microseconds()); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO app_activity (app, kind, payload, created_at) VALUES (?, 'function_execution_output', ?, ?)`, app, string(payload), output.At)
	return err
}

// ViewOfStep notes that a window a step's function opened is of that step.
func (w *Writer) ViewOfStep(view, functionRun string) error {
	_, err := w.exec(`UPDATE views SET function_run = ? WHERE id = ?`, functionRun, view)
	return err
}

// StepOfView is the step a window, or the one it was pushed over, is of; ""
// for none.
func (store *Store) StepOfView(ctx context.Context, view, root string) (string, error) {
	step := ""
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(function_run, '') FROM views WHERE id IN (?, ?) AND function_run IS NOT NULL ORDER BY id = ? DESC LIMIT 1`,
		view, root, view).Scan(&step)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return step, err
}
