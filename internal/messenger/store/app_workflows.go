package store

import (
	"context"
	"encoding/json"
	"time"
)

// stepAppWorkflows has a workflow an app brings kept as one for each of its
// triggers: whose it is, which of the app's workflows, what starts it as the
// app said it, and, where it names them, whom it is for.
const stepAppWorkflows = `
ALTER TABLE workflows ADD COLUMN app TEXT NOT NULL DEFAULT '';
ALTER TABLE workflows ADD COLUMN app_workflow TEXT NOT NULL DEFAULT '';
ALTER TABLE workflows ADD COLUMN app_trigger TEXT NOT NULL DEFAULT '{}';
ALTER TABLE workflows ADD COLUMN reach TEXT NOT NULL DEFAULT '{}';
CREATE INDEX workflows_app ON workflows(app) WHERE app != '';
`

// Reach is whom an app's trigger is for, where it names them: people, those
// in some channels, workspaces' and organizations' members.
type Reach struct {
	Users    []string `json:"user_ids,omitempty"`
	Channels []string `json:"channel_ids,omitempty"`
	Teams    []string `json:"team_ids,omitempty"`
	Orgs     []string `json:"org_ids,omitempty"`
}

// appReaches is whether a person a column names may start an app's workflow
// (at w): everyone, those who look after the app, or those it names.
func appReaches(user string) string {
	return `(w.usable = 'everyone'
		OR w.usable = 'managers' AND EXISTS (SELECT 1 FROM app_collaborators AS ac WHERE ac.app = w.app AND ac.user = ` + user + `)
		OR w.usable = 'chosen' AND (
			EXISTS (SELECT 1 FROM json_each(w.reach, '$.user_ids') AS r JOIN users AS ru ON ru.id = r.value WHERE ru.pk = ` + user + `)
			OR EXISTS (SELECT 1 FROM json_each(w.reach, '$.channel_ids') AS r JOIN conversations AS rc ON rc.id = r.value
				JOIN conversation_members AS rm ON rm.conversation = rc.pk AND rm.user = ` + user + `)
			OR EXISTS (SELECT 1 FROM json_each(w.reach, '$.team_ids') AS r
				JOIN workspace_members AS rw ON rw.workspace = r.value AND rw.user = ` + user + ` AND rw.left_at IS NULL)
			OR EXISTS (SELECT 1 FROM json_each(w.reach, '$.org_ids') AS r
				JOIN org_members AS ro ON ro.org = r.value AND ro.user = ` + user + ` AND ro.deactivated_at IS NULL)))`
}

// appWorkflowFor says whether a person may start an app's workflow.
func (store *Store) appWorkflowFor(ctx context.Context, workflow string, user int64) (bool, error) {
	var may bool
	err := store.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM workflows AS w WHERE w.id = ?1 AND w.published IS NOT NULL AND `+appReaches("?2")+`)`, workflow, user).Scan(&may)
	return may, err
}

// NewAppWorkflow keeps an app's workflow by a new trigger, running from now
// on: next is when its schedule first starts it, 0 for none.
func (w *Writer) NewAppWorkflow(one Workflow, next int64) error {
	_, err := w.exec(`INSERT INTO workflows (id, org, workspace, title, about, draft, published, bot, link, secret, usable, copyable, created_by, created_at,
			updated_by, updated_at, published_by, published_at, next_at, app, app_workflow, app_trigger)
		VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6, ?7, ?8, ?9, 'everyone', 'managers', ?10, ?11, ?10, ?11, ?10, ?11, nullif(?12, 0), ?13, ?14, ?15)`,
		one.ID, one.Org, one.Workspace, one.Title, one.About, one.Published, one.Bot, one.Link, one.Secret, one.CreatedBy, one.CreatedAt, next,
		one.App, one.AppWorkflow, one.AppTrigger)
	return err
}

// SaveAppWorkflow keeps an app's workflow as its trigger, or its app's
// manifest, says it now.
func (w *Writer) SaveAppWorkflow(one Workflow, next int64) error {
	_, err := w.exec(`UPDATE workflows SET title = ?, about = ?, draft = ?, published = ?, app_workflow = ?, app_trigger = ?, next_at = nullif(?, 0), updated_at = ? WHERE id = ?`,
		one.Title, one.About, one.Published, one.Published, one.AppWorkflow, one.AppTrigger, next, one.UpdatedAt, one.ID)
	return err
}

// SetReach sets whom an app's workflow is for: usable as Workflow's, and
// those it names.
func (w *Writer) SetReach(workflow, usable string, reach Reach) error {
	kept, err := json.Marshal(reach)
	if err != nil {
		return err
	}
	_, err = w.exec(`UPDATE workflows SET usable = ?, reach = ? WHERE id = ?`, usable, string(kept), workflow)
	return err
}

// AppWorkflows are an app's workflows in a workspace ("" for any), each by
// one of its triggers, the last made first.
func (store *Store) AppWorkflows(ctx context.Context, app, workspace string) ([]Workflow, error) {
	return store.workflows(ctx, `WHERE w.app = ?1 AND w.app != '' AND w.deleted_at IS NULL AND (?2 = '' OR w.workspace = ?2) ORDER BY w.created_at DESC, w.id`, app, workspace)
}

// stopAppWorkflows lets go of what started an app's workflows where an
// installation of it stood.
func (w *Writer) stopAppWorkflows(installation string, at time.Time) error {
	rows, err := w.tx.QueryContext(w.ctx, `SELECT w.id FROM workflows AS w JOIN app_installations AS i ON i.app = w.app
		WHERE i.id = ? AND w.deleted_at IS NULL AND w.org = i.org AND (i.workspace IS NULL OR w.workspace = i.workspace)`, installation)
	if err != nil {
		return err
	}
	gone := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		gone = append(gone, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range gone {
		if err := w.DeleteWorkflow(id, at); err != nil {
			return err
		}
	}
	return nil
}
