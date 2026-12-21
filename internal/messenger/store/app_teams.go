package store

import (
	"slices"
	"time"
)

// An app installed over a whole organization, as Slack's organization-wide
// (org-ready) app: installed once, by an administrator of the
// organization, it reaches no workspace until they add it to some — those
// it is added to are where its tokens read and what it is told of, and
// taking it out of one leaves it installed in the others.

// stepAppTeams keeps the workspaces each installation over a whole
// organization is added to. One kept before reached every workspace of its
// organization: it is added to each of them, so it reaches what it did.
const stepAppTeams = `
CREATE TABLE app_installation_teams (
	installation TEXT NOT NULL REFERENCES app_installations(id),
	workspace TEXT NOT NULL REFERENCES workspaces(id),
	added_by INTEGER REFERENCES users(pk),
	added_at INTEGER NOT NULL,
	PRIMARY KEY (installation, workspace)
) STRICT;
CREATE INDEX app_installation_teams_workspace ON app_installation_teams(workspace);
INSERT INTO app_installation_teams (installation, workspace, added_by, added_at)
	SELECT i.id, w.id, i.installed_by, i.installed_at FROM app_installations AS i JOIN workspaces AS w ON w.org = i.org
	WHERE i.workspace IS NULL AND i.uninstalled_at IS NULL AND w.deleted_at IS NULL;
`

// stepGrantOrg keeps, with a person's yes an app trades for its tokens,
// whether it was to install it over their whole organization and the
// workspaces of it they chose to add it to now — as Slack's installing page
// asks of an app that may be (org-ready).
const stepGrantOrg = `
ALTER TABLE oauth_grants ADD COLUMN org_install INTEGER NOT NULL DEFAULT 0;
ALTER TABLE oauth_grants ADD COLUMN team_ids TEXT NOT NULL DEFAULT '';
`

// stepForNewTeams keeps whether an installation over a whole organization is
// added to each workspace made in it later (Slack's "Default for future
// workspaces").
const stepForNewTeams = `
ALTER TABLE app_installations ADD COLUMN for_new_teams INTEGER NOT NULL DEFAULT 0;
`

// SetForNewTeams says whether an installation over a whole organization is
// added to each workspace made in it from now on.
func (w *Writer) SetForNewTeams(installation string, on bool) error {
	_, err := w.exec(`UPDATE app_installations SET for_new_teams = ? WHERE id = ?`, on, installation)
	return err
}

// Covers says whether an installation reaches a workspace: its own, or one
// its organization's installation is added to.
func (one Installation) Covers(workspace string) bool {
	if one.Workspace != "" {
		return one.Workspace == workspace
	}
	return workspace != "" && slices.Contains(one.Teams, workspace)
}

// Places are the workspaces an installation reaches.
func (one Installation) Places() []string {
	if one.Workspace != "" {
		return []string{one.Workspace}
	}
	return slices.Clone(one.Teams)
}

// WithinInstallation is the file as an installation's tokens read it: of the
// workspaces it reaches (Within).
func (store *Store) WithinInstallation(one Installation) *Store {
	if one.Workspace != "" {
		return store.Within(one.Workspace)
	}
	return store.WithinAny(one.Teams)
}

// AddTeams adds an installation over a whole organization to workspaces of
// it; those it is in already are passed over. The ones it was newly added
// to are returned.
func (w *Writer) AddTeams(installation string, workspaces []string, by int64, at time.Time) ([]string, error) {
	added := []string{}
	for _, workspace := range workspaces {
		result, err := w.exec(`INSERT INTO app_installation_teams (installation, workspace, added_by, added_at) VALUES (?, ?, nullif(?, 0), ?)
			ON CONFLICT (installation, workspace) DO NOTHING`, installation, workspace, by, at.Unix())
		if err != nil {
			return nil, err
		}
		if n, err := result.RowsAffected(); err != nil {
			return nil, err
		} else if n > 0 {
			added = append(added, workspace)
		}
	}
	return added, nil
}

// RemoveTeams takes an installation over a whole organization out of
// workspaces; those it isn't in are passed over. The ones it left are
// returned.
func (w *Writer) RemoveTeams(installation string, workspaces []string) ([]string, error) {
	removed := []string{}
	for _, workspace := range workspaces {
		result, err := w.exec(`DELETE FROM app_installation_teams WHERE installation = ? AND workspace = ?`, installation, workspace)
		if err != nil {
			return nil, err
		}
		if n, err := result.RowsAffected(); err != nil {
			return nil, err
		} else if n > 0 {
			removed = append(removed, workspace)
		}
	}
	return removed, nil
}
