package store

import "context"

// workflowPage is how many workflows EachWorkflow holds at once: as many
// definitions as are read together.
const workflowPage = 100

// EachWorkflow goes through all a workspace's workflows, whoever manages
// them, a page at a time from the one changed longest ago, until each says
// to stop or there are no more: never more of them held at once than a
// page. One changed meanwhile comes later, if at all, and once.
func (store *Store) EachWorkflow(ctx context.Context, workspace string, each func(Workflow) (bool, error)) error {
	seen := map[string]bool{}
	at, after := int64(-1), ""
	for {
		page, err := store.workflows(ctx, `WHERE w.workspace = ? AND w.deleted_at IS NULL AND w.updated_at >= ? AND (w.updated_at > ? OR w.id > ?)
			ORDER BY w.updated_at, w.id LIMIT ?`, workspace, at, at, after, workflowPage)
		if err != nil {
			return err
		}
		for _, one := range page {
			if seen[one.ID] {
				continue
			}
			seen[one.ID] = true
			if more, err := each(one); err != nil || !more {
				return err
			}
		}
		if len(page) < workflowPage {
			return nil
		}
		at, after = page[len(page)-1].UpdatedAt, page[len(page)-1].ID
	}
}
