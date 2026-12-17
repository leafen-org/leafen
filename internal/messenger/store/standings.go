package store

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
)

// MembersByAccount says of accounts whether each is a workspace's member
// (true) or a guest in the workspaces they are in (false); one in none is
// left out.
func (store *Store) MembersByAccount(ctx context.Context, accounts []string) (map[string]bool, error) {
	ids, err := json.Marshal(append([]string{}, accounts...))
	if err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT u.account_id, max(m.role NOT IN ('multi_channel_guest', 'single_channel_guest'))
		FROM users u JOIN workspace_members m ON m.user = u.pk JOIN workspaces w ON w.id = m.workspace
		WHERE u.account_id IN (SELECT value FROM json_each(?)) AND u.deactivated_at IS NULL AND m.left_at IS NULL AND w.deleted_at IS NULL
		GROUP BY u.account_id`, string(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var account string
		var member bool
		if err := rows.Scan(&account, &member); err != nil {
			return nil, err
		}
		found[account] = member
	}
	return found, rows.Err()
}

// MembersVersion changes whenever an answer of MembersByAccount may have:
// it is made of every member's account, place and whether they are here.
func (store *Store) MembersVersion(ctx context.Context) (string, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT m.workspace, u.account_id, m.role, m.left_at IS NULL AND u.deactivated_at IS NULL AND w.deleted_at IS NULL
		FROM workspace_members m JOIN users u ON u.pk = m.user JOIN workspaces w ON w.id = m.workspace
		WHERE u.account_id IS NOT NULL ORDER BY m.workspace, m.user`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	sum := fnv.New64a()
	for rows.Next() {
		var workspace, account, role string
		var here bool
		if err := rows.Scan(&workspace, &account, &role, &here); err != nil {
			return "", err
		}
		fmt.Fprintln(sum, workspace, account, role, here)
	}
	return fmt.Sprintf("%016x", sum.Sum64()), rows.Err()
}
