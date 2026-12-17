package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// The writes that look for what they change find it by an index: none walks
// a whole table.
func TestWritesUseIndexes(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	for _, query := range []string{
		`DELETE FROM activity WHERE key = 'k' AND key != ''`,
		`UPDATE tokens SET revoked_at = 1 WHERE function_run = 'f' AND revoked_at IS NULL`,
		`DELETE FROM tokens WHERE hash IN (SELECT hash FROM tokens WHERE function_run IS NOT NULL AND expires_at < 1 LIMIT 5)`,
		`UPDATE messages SET edited_by = 2 WHERE edited_by = 1`,
		`UPDATE file_shares SET shared_by = 2 WHERE shared_by = 1`,
		`UPDATE conversations SET created_by = 2 WHERE created_by = 1`,
		`UPDATE OR IGNORE dm_pairs SET low = 1 WHERE low = 1 OR high = 1`,
		`SELECT d.user FROM off_hours_due AS d WHERE d.at <= 1 ORDER BY d.at LIMIT 5`,
		`DELETE FROM conversation_tabs WHERE kind IN ('canvas', 'list') AND target = (SELECT id FROM files WHERE pk = 1)`,
		`SELECT DISTINCT i.server FROM conversation_tabs AS t JOIN connect_invites AS i ON i.conversation = t.conversation
			WHERE t.target = 'F' AND i.status = 'approved' AND i.direction = 'outgoing' AND i.server IS NOT NULL`,
		`SELECT t.conversation, t.id, t.no_updates FROM conversation_tabs AS t JOIN conversations AS c ON c.pk = t.conversation AND c.archived_at IS NULL
			WHERE t.kind = 'canvas' AND t.target = 'F'`,
		`SELECT d.clients FROM daily_clients AS d WHERE d.user = 1 ORDER BY d.day DESC LIMIT 1`,
	} {
		rows, err := store.db.QueryContext(ctx, `EXPLAIN QUERY PLAN `+query)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		plan := []string{}
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			plan = append(plan, detail)
		}
		rows.Close()
		for _, step := range plan {
			if strings.HasPrefix(step, "SCAN ") && !strings.HasPrefix(step, "SCAN CONSTANT") && !strings.Contains(step, "json_each") {
				t.Errorf("%s walks a table: %v", query, plan)
			}
		}
	}
}
