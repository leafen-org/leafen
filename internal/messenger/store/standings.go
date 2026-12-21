package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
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
// a number every write that changes who is a member of a workspace, their
// role or whether they are here counts up as it is made (stepMembersVersion),
// beside when the file was opened, so a file put in its place says so too.
// It reads one row however many people there are.
func (store *Store) MembersVersion(ctx context.Context) (string, error) {
	var counted string
	err := store.db.QueryRowContext(ctx, `SELECT value FROM messenger_meta WHERE key = '`+membersVersionKey+`'`).Scan(&counted)
	if errors.Is(err, sql.ErrNoRows) {
		counted, err = "", nil
	}
	return store.opened + "." + counted, err
}

// membersVersionKey is where the file counts its changes of members.
const membersVersionKey = "members_version"

// stepMembersVersion has the file count its changes of who is a member of
// each workspace, as the writes are made: someone joining, leaving, coming
// back or taken out, a role changed, an account deactivated or given back,
// a workspace deleted or brought back.
const stepMembersVersion = `
INSERT INTO messenger_meta (key, value) VALUES ('` + membersVersionKey + `', '0') ON CONFLICT DO NOTHING;
CREATE TRIGGER members_version_joined AFTER INSERT ON workspace_members
BEGIN ` + membersCounted + ` END;
CREATE TRIGGER members_version_changed AFTER UPDATE OF workspace, user, role, left_at ON workspace_members
	WHEN old.workspace IS NOT new.workspace OR old.user IS NOT new.user OR old.role IS NOT new.role OR old.left_at IS NOT new.left_at
BEGIN ` + membersCounted + ` END;
CREATE TRIGGER members_version_gone AFTER DELETE ON workspace_members
BEGIN ` + membersCounted + ` END;
CREATE TRIGGER members_version_users AFTER UPDATE OF account_id, deactivated_at ON users
	WHEN (old.account_id IS NOT new.account_id OR old.deactivated_at IS NOT new.deactivated_at)
		AND EXISTS (SELECT 1 FROM workspace_members WHERE user = new.pk)
BEGIN ` + membersCounted + ` END;
CREATE TRIGGER members_version_workspaces AFTER UPDATE OF deleted_at ON workspaces
	WHEN old.deleted_at IS NOT new.deleted_at
BEGIN ` + membersCounted + ` END;
CREATE TRIGGER members_version_workspaces_gone AFTER DELETE ON workspaces
BEGIN ` + membersCounted + ` END;
`

// membersCounted counts one more change of members.
const membersCounted = `UPDATE messenger_meta SET value = CAST(CAST(value AS INTEGER) + 1 AS TEXT) WHERE key = '` + membersVersionKey + `';`
