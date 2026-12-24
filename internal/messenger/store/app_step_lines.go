package store

import "encoding/json"

// What a run of an app's workflow says of each of its steps in the app's
// activity, as Slack's apps.activities.list: when the step began
// (workflow_step_started) and how it ended (workflow_step_execution_result).
// Each is kept as it was said, beside what the app's code wrote, for as long.

// StepLine is a line of an app's activity about a step of its workflow.
type StepLine struct {
	Kind, Level      string
	Trace, Component string
	Payload          map[string]any
	// At is when, in microseconds.
	At int64
}

// AddAppStepLine keeps a line about a step of an app's workflow, letting go
// of those of its kind longer ago than an app's activity is kept.
func (w *Writer) AddAppStepLine(app string, line StepLine) error {
	kept, err := json.Marshal(map[string]any{"trace_id": line.Trace, "component_id": line.Component, "payload": line.Payload})
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM app_activity WHERE app = ? AND kind = ? AND created_at < ?`, app, line.Kind, line.At-outputKept.Microseconds()); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO app_activity (app, level, kind, payload, created_at) VALUES (?, ?, ?, ?, ?)`, app, line.Level, line.Kind, string(kept), line.At)
	return err
}

// Step is what a line about a step of an app's workflow says.
func (line ActivityLine) Step() StepLine {
	said := struct {
		Trace     string         `json:"trace_id"`
		Component string         `json:"component_id"`
		Payload   map[string]any `json:"payload"`
	}{}
	_ = json.Unmarshal([]byte(line.Payload), &said)
	return StepLine{Level: line.Level, Trace: said.Trace, Component: said.Component, Payload: said.Payload, At: line.At}
}
