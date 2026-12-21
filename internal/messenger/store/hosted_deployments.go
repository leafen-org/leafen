package store

import (
	"encoding/json"
)

// Deployment is one deploy of an app's code, or the code let go of with the
// app, as its activity says it (Slack's function_deployment): Create,
// Update or Delete, by whom in which workspace, and how large the bundle
// was — none said for Delete.
type Deployment struct {
	Action, Team, User string
	SizeKB             int64
	// At is when, in microseconds.
	At int64
}

// AddDeployment keeps a deploy in the app's activity, letting go of those
// longer ago than its activity is kept.
func (w *Writer) AddDeployment(app string, one Deployment) error {
	payload := map[string]any{"action": one.Action, "team_id": one.Team, "user_id": one.User}
	if one.Action != "Delete" {
		payload["bundle_size_kb"] = one.SizeKB
	}
	written, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := w.exec(`DELETE FROM app_activity WHERE app = ? AND kind = 'function_deployment' AND created_at < ?`,
		app, one.At-outputKept.Microseconds()); err != nil {
		return err
	}
	_, err = w.exec(`INSERT INTO app_activity (app, kind, payload, created_at) VALUES (?, 'function_deployment', ?, ?)`, app, string(written), one.At)
	return err
}

// Deployed says whether an app has code deployed.
func (w *Writer) Deployed(app string) (bool, error) {
	count := 0
	err := w.row(`SELECT count(*) FROM hosted_deploys WHERE app = ?`, app).Scan(&count)
	return count > 0, err
}
