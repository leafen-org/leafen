package store

import (
	"context"
	"encoding/json"
)

// WorkflowsWanted narrows AllWorkflows: to those whose name or description
// has the text, those made by "app" or by "people", those of one app, the
// "published" ones or the "unpublished", those every one of the people named
// (Managers, by their IDs) manages, and those nobody does; what is left empty
// keeps to nothing. They come by their names, from the last with Down.
type WorkflowsWanted struct {
	Text, Made, App, Status string
	Managers                []string
	Unmanaged, Down         bool
}

const workflowsWanted = `w.workspace = ?1 AND w.deleted_at IS NULL AND (?2 = '' OR instr(lower(w.title || ' ' || w.about), lower(?2)) > 0)
	AND CASE ?3 WHEN 'app' THEN w.app != '' WHEN 'people' THEN w.app = '' ELSE 1 END AND (?4 = '' OR w.app = ?4)
	AND CASE ?5 WHEN 'published' THEN w.published IS NOT NULL WHEN 'unpublished' THEN w.published IS NULL ELSE 1 END
	AND (SELECT count(DISTINCT u.id) FROM workflow_people AS wp JOIN users AS u ON u.pk = wp.user
		WHERE wp.workflow = w.id AND wp.manages = 1 AND u.id IN (SELECT value FROM json_each(?6))) = json_array_length(?6)
	AND (?7 = 0 OR NOT EXISTS (SELECT 1 FROM workflow_people WHERE workflow = w.id AND manages = 1))`

// AllWorkflows are a workspace's, whoever manages them, limit of them after
// so many (all of them for a limit under 0), and how many there are in all.
func (store *Store) AllWorkflows(ctx context.Context, workspace string, wanted WorkflowsWanted, after, limit int) ([]Workflow, int, error) {
	managers, err := json.Marshal(append([]string{}, wanted.Managers...))
	if err != nil {
		return nil, 0, err
	}
	args := []any{workspace, wanted.Text, wanted.Made, wanted.App, wanted.Status, string(managers), wanted.Unmanaged}
	total := 0
	if err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM workflows AS w WHERE `+workflowsWanted, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	way := map[bool]string{true: "DESC", false: "ASC"}[wanted.Down]
	found, err := store.workflows(ctx, `WHERE `+workflowsWanted+` ORDER BY lower(w.title) `+way+`, w.id LIMIT ?8 OFFSET ?9`, append(args, limit, after)...)
	return found, total, err
}
