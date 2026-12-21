package store

import (
	"database/sql"
	"errors"
)

// Where an import is a workspace's: what came into one workspace of an
// organization isn't another's.

// BroughtInto is what a channel of Slack's became in a workspace: "" for one
// that hasn't come, or came into another workspace of the organization.
func (w *Writer) BroughtInto(team, source, workspace string) (string, error) {
	var id string
	err := w.row(`SELECT m.target_id FROM import_id_map AS m JOIN conversations AS c ON c.id = m.target_id
		WHERE m.source_team = ?1 AND m.source_id = ?2 AND c.erased_at IS NULL AND (c.org_wide = 1
			OR NOT EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk)
			OR EXISTS (SELECT 1 FROM conversation_workspaces AS cw WHERE cw.conversation = c.pk AND cw.workspace = ?3))`, team, source, workspace).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
