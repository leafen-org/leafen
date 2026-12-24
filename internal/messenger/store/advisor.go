package store

import "context"

// What the security advisor keeps among a workspace's settings: the cards
// its administrators put away and when ({"sso": 1766400000}), and when the
// audit log was last read through its API from it.
const (
	AdvisorArchived = "advisor_archived"
	AuditAPIReadAt  = "audit_api_read_at"
)

// PutAdviceAway keeps when one of the advisor's cards was put away, or, at 0,
// that it is back. The card is one of the advisor's own names.
func (w *Writer) PutAdviceAway(workspace, card string, at int64) error {
	if at == 0 {
		_, err := w.exec(`UPDATE workspace_settings SET value = json_remove(value, '$.' || ?) WHERE workspace = ? AND key = ?`, card, workspace, AdvisorArchived)
		return err
	}
	_, err := w.exec(`INSERT INTO workspace_settings (workspace, key, value) VALUES (?1, ?2, json_object(?3, ?4))
		ON CONFLICT (workspace, key) DO UPDATE SET value = json_set(value, '$.' || ?3, ?4)`, workspace, AdvisorArchived, card, at)
	return err
}

// AuditAPIRead is when an organization's audit log was last read through its
// API, from any of its workspaces, 0 for never noted.
func (store *Store) AuditAPIRead(ctx context.Context, org string) (int64, error) {
	var at int64
	err := store.db.QueryRowContext(ctx, `SELECT ifnull(max(CAST(s.value AS INTEGER)), 0) FROM workspaces AS w
		JOIN workspace_settings AS s ON s.workspace = w.id AND s.key = ? WHERE w.org = ?`, AuditAPIReadAt, org).Scan(&at)
	return at, err
}
