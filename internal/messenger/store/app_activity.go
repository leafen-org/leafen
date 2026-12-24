package store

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

// FunctionOutcome is one step an app was asked to do and how it went, when
// it began and ended (StartedAt, EndedAt) kept to the microsecond.
type FunctionOutcome struct {
	FunctionRun
	Error string
}
