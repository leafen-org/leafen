package store

// What a workspace's directory card says of it, read by the few rows that
// say it: how many are active in it (a count), its administrators (those
// with a role, found by it), its primary owner (one row) — never everyone
// in it, whole, to tell three things.

import (
	"context"
	"strings"
)

// stepRolesFound lets a workspace's and an organization's administrators be
// found by their role.
const stepRolesFound = `
CREATE INDEX workspace_members_role ON workspace_members(workspace, role) WHERE role != 'member';
CREATE INDEX org_members_role ON org_members(org, role) WHERE role != 'member';
`

// WorkspaceCard is what a workspace's directory card says of its people.
type WorkspaceCard struct {
	Active int
	// Admins are the names of its administrators and owners, by name.
	Admins []string
	// Owner and OwnerEmail are its primary owner's.
	Owner, OwnerEmail string
}

// WorkspaceCards are what the cards of an organization's workspaces say of
// their people, by workspace.
func (store *Store) WorkspaceCards(ctx context.Context, org string) (map[string]*WorkspaceCard, error) {
	cards := map[string]*WorkspaceCard{}
	card := func(workspace string) *WorkspaceCard {
		if cards[workspace] == nil {
			cards[workspace] = &WorkspaceCard{Admins: []string{}}
		}
		return cards[workspace]
	}
	rows, err := store.db.QueryContext(ctx, `SELECT wm.workspace, count(*) FROM workspaces AS w JOIN workspace_members AS wm ON wm.workspace = w.id
		JOIN users AS u ON u.pk = wm.user WHERE w.org = ? AND u.kind = 'person' AND u.deactivated_at IS NULL AND wm.left_at IS NULL GROUP BY wm.workspace`, org)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var workspace string
		var active int
		if err := rows.Scan(&workspace, &active); err != nil {
			rows.Close()
			return nil, err
		}
		card(workspace).Active = active
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	// An administrator by the workspace's role, or by the organization's
	// where the workspace's is no owner's or guest's (as personColumns says).
	rows, err = store.db.QueryContext(ctx, `SELECT wm.workspace, coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.tomb_name, '')
		FROM workspaces AS w JOIN workspace_members AS wm ON wm.workspace = w.id JOIN users AS u ON u.pk = wm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = w.org
		WHERE w.org = ?1 AND u.kind = 'person' AND u.deactivated_at IS NULL AND wm.left_at IS NULL
			AND (wm.role IN ('primary_owner', 'owner', 'admin') OR wm.role = 'member' AND u.pk IN
				(SELECT user FROM org_members WHERE org = ?1 AND role != 'member' AND deactivated_at IS NULL))
		ORDER BY wm.workspace, lower(coalesce(nullif(p.real_name, ''), u.tomb_name, u.id))`, org)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var workspace, name string
		if err := rows.Scan(&workspace, &name); err != nil {
			rows.Close()
			return nil, err
		}
		card(workspace).Admins = append(card(workspace).Admins, name)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	rows, err = store.db.QueryContext(ctx, `SELECT wm.workspace, u.id, ifnull(p.email, '') FROM workspaces AS w
		JOIN workspace_members AS wm ON wm.workspace = w.id AND wm.role = 'primary_owner' JOIN users AS u ON u.pk = wm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = w.org WHERE w.org = ?`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var workspace, owner, email string
		if err := rows.Scan(&workspace, &owner, &email); err != nil {
			return nil, err
		}
		card(workspace).Owner, card(workspace).OwnerEmail = owner, email
	}
	return cards, rows.Err()
}

// WorkspacesNaming are the workspaces of an organization an active person
// is in whose name or email address holds words, already lower case.
func (store *Store) WorkspacesNaming(ctx context.Context, org, words string) (map[string]bool, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT wm.workspace, ifnull(p.display_name, ''), coalesce(nullif(p.real_name, ''), u.tomb_name, ''), ifnull(p.email, '')
		FROM workspaces AS w JOIN workspace_members AS wm ON wm.workspace = w.id JOIN users AS u ON u.pk = wm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = w.org
		WHERE w.org = ? AND u.kind = 'person' AND u.deactivated_at IS NULL AND wm.left_at IS NULL`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]bool{}
	for rows.Next() {
		var workspace string
		names := make([]string, 3)
		if err := rows.Scan(&workspace, &names[0], &names[1], &names[2]); err != nil {
			return nil, err
		}
		for _, name := range names {
			if name != "" && strings.Contains(strings.ToLower(name), words) {
				found[workspace] = true
				break
			}
		}
	}
	return found, rows.Err()
}

// PrimaryOwner is who holds a workspace's seat of primary owner.
type PrimaryOwner struct {
	Name, AccountID string
	// Here is whether they are in the workspace still.
	Here bool
}

// PrimaryOwners are who holds each workspace's seat of primary owner, by
// workspace: someone gone too, whose seat it stays until it is handed on.
func (store *Store) PrimaryOwners(ctx context.Context) (map[string]PrimaryOwner, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT wm.workspace, coalesce(nullif(p.display_name, ''), nullif(p.real_name, ''), u.tomb_name, ''), ifnull(u.account_id, ''),
			u.deactivated_at IS NULL AND wm.left_at IS NULL
		FROM workspace_members AS wm JOIN workspaces AS w ON w.id = wm.workspace JOIN users AS u ON u.pk = wm.user
		LEFT JOIN profiles AS p ON p.user = u.pk AND p.org = w.org WHERE wm.role = 'primary_owner'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := map[string]PrimaryOwner{}
	for rows.Next() {
		workspace, owner := "", PrimaryOwner{}
		if err := rows.Scan(&workspace, &owner.Name, &owner.AccountID, &owner.Here); err != nil {
			return nil, err
		}
		owners[workspace] = owner
	}
	return owners, rows.Err()
}
