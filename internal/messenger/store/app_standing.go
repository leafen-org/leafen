package store

import (
	"context"
	"database/sql"
	"errors"
)

// Standing is what a user is to an app in one place it is installed: in a
// workspace, or over the whole organization (Workspace ""). An app installed
// nowhere has one of no Installation.
type Standing struct {
	App, Installation, Workspace string
	// OrgRole and Role are their roles in its organization and in its
	// workspace, "" where they are no member: there, the higher of the two.
	OrgRole, Role string
	// LooksAfter is whether they look after the app, and Made whether they made
	// it.
	LooksAfter, Made bool
	// Member is whether they are a member, no guest, where the app is: in that
	// workspace, or in one it is added to over the organization; of an app in no
	// workspace, in any of the organization's.
	Member bool
	// Rules are the workspace's, as it keeps them, "" for the first ones.
	Rules string
}

const standingsQuery = `SELECT a.id, ifnull(i.id, ''), ifnull(i.workspace, ''),
	ifnull((SELECT role FROM org_members WHERE org = a.org AND user = ?1 AND deactivated_at IS NULL), ''),
	ifnull((SELECT role FROM workspace_members WHERE workspace = i.workspace AND user = ?1 AND left_at IS NULL), ''),
	EXISTS (SELECT 1 FROM app_collaborators WHERE app = a.id AND user = ?1), ifnull(a.created_by, 0) = ?1,
	EXISTS (SELECT 1 FROM workspace_members AS m JOIN workspaces AS w ON w.id = m.workspace WHERE m.user = ?1 AND m.left_at IS NULL
		AND w.org = a.org AND w.deleted_at IS NULL AND m.role NOT IN ('multi_channel_guest', 'single_channel_guest')
		AND CASE WHEN i.workspace IS NOT NULL THEN m.workspace = i.workspace
			WHEN EXISTS (SELECT 1 FROM app_installation_teams WHERE installation = i.id)
				THEN m.workspace IN (SELECT workspace FROM app_installation_teams WHERE installation = i.id)
			ELSE true END),
	ifnull((SELECT value FROM workspace_settings WHERE workspace = i.workspace AND key = 'rules'), '')
	FROM apps AS a LEFT JOIN app_installations AS i ON i.app = a.id AND i.uninstalled_at IS NULL WHERE `

const standingsOrder = ` ORDER BY a.id, i.installed_at, i.id`

func standings(rows *sql.Rows, err error) ([]Standing, error) {
	if err != nil {
		return nil, err
	}
	all := []Standing{}
	for rows.Next() {
		one := Standing{}
		if err := rows.Scan(&one.App, &one.Installation, &one.Workspace, &one.OrgRole, &one.Role, &one.LooksAfter, &one.Made, &one.Member, &one.Rules); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		// An organization's owners and administrators are so in each of its
		// workspaces they are in, guests excepted (personColumns).
		if one.Role == "member" && one.OrgRole != "" {
			one.Role = one.OrgRole
		}
		all = append(all, one)
	}
	return all, errors.Join(rows.Err(), rows.Close())
}

// Standings are what a user is to an app in each place it is installed.
func (store *Store) Standings(ctx context.Context, app string, user int64) ([]Standing, error) {
	return standings(store.db.QueryContext(ctx, standingsQuery+`a.id = ?2`+standingsOrder, user, app))
}

// AllStandings are those of every app of an organization, by the app.
func (store *Store) AllStandings(ctx context.Context, org string, user int64) (map[string][]Standing, error) {
	all, err := standings(store.db.QueryContext(ctx, standingsQuery+`a.org = ?2 AND a.deleted_at IS NULL`+standingsOrder, user, org))
	by := map[string][]Standing{}
	for _, one := range all {
		by[one.App] = append(by[one.App], one)
	}
	return by, err
}

// Standings are those as they are in the write that goes by them, so that
// nothing changes between the two.
func (w *Writer) Standings(app string, user int64) ([]Standing, error) {
	return standings(w.tx.QueryContext(w.ctx, standingsQuery+`a.id = ?2`+standingsOrder, user, app))
}

// AdministersEvery says whether a user administers each workspace an
// organization has, by their role in it.
func (store *Store) AdministersEvery(ctx context.Context, org string, user int64) (bool, error) {
	every := false
	err := store.db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM workspaces AS w WHERE w.org = ?1 AND w.deleted_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM workspace_members AS m WHERE m.workspace = w.id AND m.user = ?2 AND m.left_at IS NULL
			AND m.role IN ('admin', 'owner', 'primary_owner')))`, org, user).Scan(&every)
	return every, err
}
