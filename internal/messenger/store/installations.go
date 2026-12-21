package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// Installation is an app in a workspace, or ("" Workspace) over its whole
// organization, with its bot and what it was granted.
type Installation struct {
	ID, App, Org, Workspace string
	// Teams are the workspaces one over the whole organization is added to,
	// as Slack's organization-wide app is installed once and reaches only
	// the workspaces its administrators add it to (app_teams.go).
	Teams []string
	// BotUser and Bot are its bot as a user (U…) and as a bot (B…); 0 and ""
	// for an app without one.
	BotUser     int64
	Bot         string
	BotScopes   []string
	UserScopes  []string
	InstalledBy int64
	InstalledAt int64
	// ForNewTeams adds one over the whole organization to each workspace
	// made in it later, as Slack's "Default for future workspaces".
	ForNewTeams bool
}

const installationColumns = `i.id, i.app, i.org, ifnull(i.workspace, ''), ifnull(i.bot_user, 0), ifnull(i.bot, ''), i.bot_scopes, i.user_scopes, ifnull(i.installed_by, 0), i.installed_at,
	ifnull((SELECT group_concat(t.workspace) FROM (SELECT workspace FROM app_installation_teams WHERE installation = i.id ORDER BY added_at, workspace) AS t), ''),
	i.for_new_teams`

func scanInstallation(scan func(...any) error) (Installation, error) {
	one, bot, user, teams := Installation{}, "", "", ""
	err := scan(&one.ID, &one.App, &one.Org, &one.Workspace, &one.BotUser, &one.Bot, &bot, &user, &one.InstalledBy, &one.InstalledAt, &teams, &one.ForNewTeams)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	one.BotScopes, one.UserScopes, one.Teams = scopes(bot), scopes(user), scopes(teams)
	return one, err
}

func scopes(kept string) []string {
	return strings.FieldsFunc(kept, func(letter rune) bool { return letter == ',' || letter == ' ' })
}

// Installations are an organization's, or an app's of it.
func (store *Store) Installations(ctx context.Context, org, app string) ([]Installation, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i
		WHERE i.org = ?1 AND (?2 = '' OR i.app = ?2) AND i.uninstalled_at IS NULL ORDER BY i.installed_at`, org, app)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	installations := []Installation{}
	for rows.Next() {
		one, err := scanInstallation(rows.Scan)
		if err != nil {
			return nil, err
		}
		installations = append(installations, one)
	}
	return installations, rows.Err()
}

// InstallationByID is an installation that stands.
func (store *Store) InstallationByID(ctx context.Context, id string) (Installation, error) {
	return scanInstallation(store.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i WHERE i.id = ? AND i.uninstalled_at IS NULL`, id).Scan)
}

// InstallationIn is an app's installation in a workspace, its own or its
// organization's when that is added to it.
func (store *Store) InstallationIn(ctx context.Context, app string, workspace Workspace) (Installation, error) {
	return scanInstallation(store.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i
		WHERE i.app = ?1 AND i.org = ?2 AND i.uninstalled_at IS NULL AND (i.workspace = ?3
			OR i.workspace IS NULL AND EXISTS (SELECT 1 FROM app_installation_teams WHERE installation = i.id AND workspace = ?3))
		ORDER BY i.workspace IS NULL LIMIT 1`, app, workspace.Org, workspace.ID).Scan)
}

// OrgInstallation is an app's installation over its whole organization.
func (store *Store) OrgInstallation(ctx context.Context, app, org string) (Installation, error) {
	return scanInstallation(store.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i
		WHERE i.app = ? AND i.org = ? AND i.workspace IS NULL AND i.uninstalled_at IS NULL`, app, org).Scan)
}

// InstallationOfBot is the installation a bot (B…) is of, ended or not.
func (store *Store) InstallationOfBot(ctx context.Context, bot string) (Installation, error) {
	return scanInstallation(store.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i WHERE i.bot = ?
		ORDER BY i.uninstalled_at IS NOT NULL, i.installed_at DESC LIMIT 1`, bot).Scan)
}

// FormerBot is the bot an app had in a workspace it was installed in
// before, "" and 0 for none.
func (store *Store) FormerBot(ctx context.Context, app string, workspace Workspace) (string, int64, error) {
	bot, user := "", int64(0)
	err := store.db.QueryRowContext(ctx, `SELECT bot, bot_user FROM app_installations
		WHERE app = ? AND org = ? AND ifnull(workspace, '') = ? AND bot_user IS NOT NULL ORDER BY installed_at DESC LIMIT 1`, app, workspace.Org, workspace.ID).Scan(&bot, &user)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, nil
	}
	return bot, user, err
}

// Install keeps an installation, new or granted anew.
func (w *Writer) Install(one Installation, name string) error {
	var workspace, user, bot any
	if one.Workspace != "" {
		workspace = one.Workspace
	}
	if one.BotUser != 0 {
		user, bot = one.BotUser, one.Bot
	}
	if _, err := w.exec(`INSERT INTO app_installations (id, app, org, workspace, bot_user, bot, bot_scopes, user_scopes, installed_by, installed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET bot_user = excluded.bot_user, bot = excluded.bot, bot_scopes = excluded.bot_scopes, user_scopes = excluded.user_scopes`,
		one.ID, one.App, one.Org, workspace, user, bot, strings.Join(one.BotScopes, ","), strings.Join(one.UserScopes, ","), one.InstalledBy, one.InstalledAt); err != nil {
		return err
	}
	if one.BotUser == 0 {
		return nil
	}
	_, err := w.exec(`INSERT INTO bots (id, app, installation, user, name, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, installation = excluded.installation, deleted_at = NULL`,
		one.Bot, one.App, one.ID, one.BotUser, name, one.InstalledAt)
	return err
}

// Rescope gives an installation of a workspace the scopes its app was granted
// over the whole organization, as Slack passes an organization's install's
// scopes down to the installations in its workspaces: its bot's standing
// tokens, and what refreshes them, keep working with those scopes; the tokens
// people gave it keep theirs.
func (w *Writer) Rescope(installation string, bot, user []string) error {
	granted := strings.Join(bot, ",")
	for _, change := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE app_installations SET bot_scopes = ?, user_scopes = ? WHERE id = ?`, []any{granted, strings.Join(user, ","), installation}},
		{`UPDATE tokens SET scopes = ? WHERE installation = ? AND kind = 'bot' AND revoked_at IS NULL`, []any{granted, installation}},
		{`UPDATE tokens SET scopes = ? WHERE installation = ? AND kind = 'refresh' AND (scopes = '@bot' OR scopes LIKE '@bot,%') AND revoked_at IS NULL`,
			[]any{strings.Join(append([]string{"@bot"}, bot...), ","), installation}},
	} {
		if _, err := w.exec(change.sql, change.args...); err != nil {
			return err
		}
	}
	return nil
}
