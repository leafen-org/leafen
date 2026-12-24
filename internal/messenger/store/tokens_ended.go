package store

import (
	"context"
	"time"
)

// OrgLoginSet begins the set of a configuration token of a whole organization
// (ConfigSet), which goes on in the workspaces its person is still in.
const OrgLoginSet = "org-"

// EndTokensOut ends the tokens that act for a person where they are no more,
// as whatever took them out did: those of a workspace they aren't in — an app's
// installed there, or their own configuration tokens of it —, those of an app
// over the organization that is added to none of theirs, and, in no workspace
// any more, every one. The app-level tokens they made are their apps' and not
// theirs (app_level_tokens.go): the apps go on with them, and whoever
// administers an app sees them marked, theirs to end (app_access.go).
func (w *Writer) EndTokensOut(user int64, at time.Time) error {
	_, err := w.exec(`WITH mine AS (SELECT workspace FROM workspace_members WHERE user = ?1 AND left_at IS NULL)
		UPDATE tokens SET revoked_at = ?2 WHERE user = ?1 AND revoked_at IS NULL AND NOT `+appLevel+` AND (NOT EXISTS (SELECT 1 FROM mine)
			OR installation IN (SELECT id FROM app_installations WHERE workspace IS NOT NULL AND workspace NOT IN (SELECT workspace FROM mine))
			OR installation IN (SELECT installation FROM app_installation_teams GROUP BY installation HAVING sum(workspace IN (SELECT workspace FROM mine)) = 0)
			OR app IS NULL AND scopes LIKE 'config,workspace:%' AND scopes NOT LIKE 'config,workspace:%,`+OrgLoginSet+`%'
				AND NOT EXISTS (SELECT 1 FROM mine WHERE scopes || ',' LIKE 'config,workspace:' || workspace || ',%'))`, user, at.Unix())
	return err
}

// outOfQuery are the workspaces someone was in and is no more.
const outOfQuery = `SELECT workspace FROM workspace_members WHERE user = ? AND left_at IS NOT NULL ORDER BY left_at`

// OutOf are the workspaces a person was in and is no more.
func (store *Store) OutOf(ctx context.Context, user int64) ([]string, error) {
	rows, err := store.db.QueryContext(ctx, outOfQuery, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var workspace string
		if err := rows.Scan(&workspace); err != nil {
			return nil, err
		}
		out = append(out, workspace)
	}
	return out, rows.Err()
}
