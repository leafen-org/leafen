package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// stepAppsWhole is what the apps keep beside their tables' first making: a
// client secret where whoever looks after the app may see it again, whether
// it is told things over a connection of its own, the address it proved its
// own, and its picture; an app's home is a view like its windows (views).
// Nothing had been kept in the apps' tables before it. A direct message a
// person put away is kept by what had been said when they did.
const stepAppsWhole = `
ALTER TABLE apps ADD COLUMN client_secret TEXT NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN socket INTEGER NOT NULL DEFAULT 0;
ALTER TABLE apps ADD COLUMN verified_url TEXT NOT NULL DEFAULT '';
ALTER TABLE apps ADD COLUMN image_key TEXT NOT NULL DEFAULT '';
ALTER TABLE oauth_grants ADD COLUMN channel INTEGER NOT NULL DEFAULT 0;
DROP TABLE app_home_views;
ALTER TABLE conversation_members ADD COLUMN closed_ts INTEGER NOT NULL DEFAULT 0;
CREATE INDEX app_installations_app ON app_installations(app);
CREATE INDEX app_installations_bot ON app_installations(bot_user) WHERE bot_user IS NOT NULL;
CREATE INDEX bots_user ON bots(user);
CREATE INDEX incoming_webhooks_installation ON incoming_webhooks(installation);
`

// App is an app people made: what it is and does is its manifest, as
// Slack's are written.
type App struct {
	ID, Org, Name string
	Manifest      string
	ClientID      string
	ClientSecret  string
	SigningSecret string
	// Socket says it is told things over its own connection instead of at
	// an address of its.
	Socket      bool
	VerifiedURL string
	CreatedBy   int64
	CreatedAt   int64
	UpdatedAt   int64
	Deleted     bool
}

const appColumns = `a.id, ifnull(a.org, ''), a.name, a.manifest, a.client_id, a.client_secret, a.signing_secret, a.socket, a.verified_url,
	ifnull(a.created_by, 0), a.created_at, a.updated_at, a.deleted_at IS NOT NULL`

func scanApp(scan func(...any) error) (App, error) {
	app := App{}
	err := scan(&app.ID, &app.Org, &app.Name, &app.Manifest, &app.ClientID, &app.ClientSecret, &app.SigningSecret, &app.Socket, &app.VerifiedURL,
		&app.CreatedBy, &app.CreatedAt, &app.UpdatedAt, &app.Deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return app, ErrNotFound
	}
	return app, err
}

// AppByID is an app by its ID, a deleted one too (Deleted).
func (store *Store) AppByID(ctx context.Context, id string) (App, error) {
	return scanApp(store.db.QueryRowContext(ctx, `SELECT `+appColumns+` FROM apps AS a WHERE a.id = ?`, id).Scan)
}

// AppByClient is an app by its client ID, as an installing address names it.
func (store *Store) AppByClient(ctx context.Context, client string) (App, error) {
	return scanApp(store.db.QueryRowContext(ctx, `SELECT `+appColumns+` FROM apps AS a WHERE a.client_id = ? AND a.deleted_at IS NULL`, client).Scan)
}

// Apps are an organization's apps, by name.
func (store *Store) Apps(ctx context.Context, org string) ([]App, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT `+appColumns+` FROM apps AS a WHERE a.org = ? AND a.deleted_at IS NULL ORDER BY lower(a.name), a.id`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	apps := []App{}
	for rows.Next() {
		app, err := scanApp(rows.Scan)
		if err != nil {
			return nil, err
		}
		apps = append(apps, app)
	}
	return apps, rows.Err()
}

// SaveApp keeps an app, new or changed, with whoever made it among those who
// look after it, and what it offers people: its commands and shortcuts.
func (w *Writer) SaveApp(app App, commands []SlashCommand, shortcuts []Shortcut) error {
	if _, err := w.exec(`INSERT INTO apps (id, org, name, manifest, client_id, client_secret_hash, client_secret, signing_secret, socket, verified_url, created_by, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, manifest = excluded.manifest, client_secret_hash = excluded.client_secret_hash,
			client_secret = excluded.client_secret, signing_secret = excluded.signing_secret, socket = excluded.socket,
			verified_url = excluded.verified_url, updated_at = excluded.updated_at`,
		app.ID, app.Org, app.Name, app.Manifest, app.ClientID, HashToken(app.ClientSecret), app.ClientSecret, app.SigningSecret, app.Socket, app.VerifiedURL,
		app.CreatedBy, app.CreatedAt, app.UpdatedAt); err != nil {
		return err
	}
	if _, err := w.exec(`INSERT INTO app_collaborators (app, user, added_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, app.ID, app.CreatedBy, app.CreatedAt); err != nil {
		return err
	}
	for _, old := range []string{`DELETE FROM slash_commands WHERE app = ?`, `DELETE FROM shortcuts WHERE app = ?`} {
		if _, err := w.exec(old, app.ID); err != nil {
			return err
		}
	}
	for _, one := range commands {
		if _, err := w.exec(`INSERT INTO slash_commands (app, command, url, description, usage_hint, escapes) VALUES (?, ?, ?, ?, ?, ?)`,
			app.ID, one.Command, one.URL, one.Description, one.UsageHint, one.Escapes); err != nil {
			return err
		}
	}
	for _, one := range shortcuts {
		if _, err := w.exec(`INSERT INTO shortcuts (app, callback_id, kind, name, description) VALUES (?, ?, ?, ?, ?)`,
			app.ID, one.Callback, one.Kind, one.Name, one.Description); err != nil {
			return err
		}
	}
	return nil
}

// Collaborators are who looks after an app.
func (store *Store) Collaborators(ctx context.Context, app string) ([]int64, error) {
	return store.numbers(ctx, `SELECT user FROM app_collaborators WHERE app = ? ORDER BY added_at`, app)
}

// SetCollaborators says who looks after an app.
func (w *Writer) SetCollaborators(app string, users []int64, at time.Time) error {
	if _, err := w.exec(`DELETE FROM app_collaborators WHERE app = ?`, app); err != nil {
		return err
	}
	for _, user := range users {
		if _, err := w.exec(`INSERT INTO app_collaborators (app, user, added_at) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, app, user, at.Unix()); err != nil {
			return err
		}
	}
	return nil
}

// SlashCommand is a command of an app's ("/deploy"); Shortcut one of its
// entries in the shortcuts' menu or a message's.
type SlashCommand struct {
	App, Command, URL      string
	Description, UsageHint string
	// Escapes writes who and what is named in it as Slack's text format does.
	Escapes bool
}
type Shortcut struct {
	App, Callback, Kind, Name, Description string
}

// Commands are the commands and shortcuts of the apps installed in a
// workspace, or over its whole organization.
func (store *Store) Commands(ctx context.Context, workspace Workspace) ([]SlashCommand, []Shortcut, error) {
	const installed = ` FROM %s AS c JOIN app_installations AS i ON i.app = c.app AND i.uninstalled_at IS NULL AND i.org = ? AND (i.workspace IS NULL OR i.workspace = ?)`
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.app, c.command, c.url, c.description, c.usage_hint, c.escapes`+strings.Replace(installed, "%s", "slash_commands", 1)+` ORDER BY c.command`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	commands := []SlashCommand{}
	for rows.Next() {
		one := SlashCommand{}
		if err := rows.Scan(&one.App, &one.Command, &one.URL, &one.Description, &one.UsageHint, &one.Escapes); err != nil {
			return nil, nil, err
		}
		commands = append(commands, one)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	more, err := store.db.QueryContext(ctx, `SELECT DISTINCT c.app, c.callback_id, c.kind, c.name, c.description`+strings.Replace(installed, "%s", "shortcuts", 1)+` ORDER BY lower(c.name)`, workspace.Org, workspace.ID)
	if err != nil {
		return nil, nil, err
	}
	defer more.Close()
	shortcuts := []Shortcut{}
	for more.Next() {
		one := Shortcut{}
		if err := more.Scan(&one.App, &one.Callback, &one.Kind, &one.Name, &one.Description); err != nil {
			return nil, nil, err
		}
		shortcuts = append(shortcuts, one)
	}
	return commands, shortcuts, more.Err()
}

// Installation is an app in a workspace, or ("" Workspace) over its whole
// organization, with its bot and what it was granted.
type Installation struct {
	ID, App, Org, Workspace string
	// BotUser and Bot are its bot as a user (U…) and as a bot (B…); 0 and ""
	// for an app without one.
	BotUser     int64
	Bot         string
	BotScopes   []string
	UserScopes  []string
	InstalledBy int64
	InstalledAt int64
}

const installationColumns = `i.id, i.app, i.org, ifnull(i.workspace, ''), ifnull(i.bot_user, 0), ifnull(i.bot, ''), i.bot_scopes, i.user_scopes, ifnull(i.installed_by, 0), i.installed_at`

func scanInstallation(scan func(...any) error) (Installation, error) {
	one, bot, user := Installation{}, "", ""
	err := scan(&one.ID, &one.App, &one.Org, &one.Workspace, &one.BotUser, &one.Bot, &bot, &user, &one.InstalledBy, &one.InstalledAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	one.BotScopes, one.UserScopes = scopes(bot), scopes(user)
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
// organization's.
func (store *Store) InstallationIn(ctx context.Context, app string, workspace Workspace) (Installation, error) {
	return scanInstallation(store.db.QueryRowContext(ctx, `SELECT `+installationColumns+` FROM app_installations AS i
		WHERE i.app = ? AND i.org = ? AND (i.workspace IS NULL OR i.workspace = ?) AND i.uninstalled_at IS NULL
		ORDER BY i.workspace IS NULL LIMIT 1`, app, workspace.Org, workspace.ID).Scan)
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

// Uninstall ends an installation: its tokens and webhooks stop and its bot
// leaves the channels it was in.
func (w *Writer) Uninstall(id string, at time.Time) error {
	for _, change := range []string{
		`UPDATE app_installations SET uninstalled_at = ?1 WHERE id = ?2 AND uninstalled_at IS NULL`,
		`UPDATE tokens SET revoked_at = ?1 WHERE installation = ?2 AND revoked_at IS NULL`,
		`UPDATE incoming_webhooks SET revoked_at = ?1 WHERE installation = ?2 AND revoked_at IS NULL`,
		`UPDATE bots SET deleted_at = ?1 WHERE installation = ?2`,
	} {
		if _, err := w.exec(change, at.Unix(), id); err != nil {
			return err
		}
	}
	for _, change := range []string{
		`DELETE FROM conversation_members WHERE user = (SELECT bot_user FROM app_installations WHERE id = ?) AND conversation IN (SELECT pk FROM conversations WHERE kind IN ('public', 'private'))`,
		`DELETE FROM event_deliveries WHERE installation = ? AND status = 'pending'`,
	} {
		if _, err := w.exec(change, id); err != nil {
			return err
		}
	}
	return nil
}

// Token is what a token is kept as: never itself, only its hash.
type Token struct {
	Kind         string // bot, user, app
	App          string
	Installation string
	// User is whom a user token acts for, and the bot a bot token is of.
	User    int64
	Scopes  []string
	Revoked bool
	Expires int64
	// Function is the one step of a workflow it is for, "" for any call.
	Function string
}

// HashToken is what is kept of a token or a secret.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// AddToken keeps a token an app is given, in place of the ones before it of
// its kind for the same person and installation when it stands for them.
func (w *Writer) AddToken(token string, one Token, at time.Time) error {
	var installation, user any
	if one.Installation != "" {
		installation = one.Installation
	}
	if one.User != 0 {
		user = one.User
	}
	_, err := w.exec(`INSERT INTO tokens (hash, kind, app, installation, user, scopes, created_at, expires_at, function_run)
		VALUES (?, ?, ?, ?, ?, ?, ?, nullif(?, 0), nullif(?, ''))`,
		HashToken(token), one.Kind, one.App, installation, user, strings.Join(one.Scopes, ","), at.Unix(), one.Expires, one.Function)
	return err
}

// RevokeTokens ends an installation's tokens of a kind — a person's alone
// (user), or every one's (0).
func (w *Writer) RevokeTokens(installation, kind string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE installation = ? AND kind = ? AND (?4 = 0 OR user = ?4) AND revoked_at IS NULL`, at.Unix(), installation, kind, user)
	if err != nil {
		return err
	}
	return w.revokeRefresh(installation, kind, user, at)
}

// revokeRefresh ends the refresh tokens an installation's tokens of a kind
// are got with: what ends those ends the way to more of them.
func (w *Writer) revokeRefresh(installation, kind string, user int64, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ?1 WHERE installation = ?2 AND kind = 'refresh' AND (scopes = '@' || ?3 OR scopes LIKE '@' || ?3 || ',%')
		AND (?4 = 0 OR user = ?4) AND revoked_at IS NULL`, at.Unix(), installation, kind, user)
	return err
}

// GiveUpToken ends a token its app gives up, and what it would be refreshed
// with.
func (w *Writer) GiveUpToken(token string, at time.Time) (bool, error) {
	changed, err := w.RevokeToken(token, at)
	if err != nil || !changed {
		return changed, err
	}
	var installation, kind string
	var user int64
	// A token for one step of a workflow is refreshed with nothing.
	if err := w.row(`SELECT iif(function_run IS NULL, ifnull(installation, ''), ''), kind, ifnull(user, 0) FROM tokens WHERE hash = ?`, HashToken(token)).
		Scan(&installation, &kind, &user); err != nil {
		return changed, err
	}
	if installation == "" || kind != "bot" && kind != "user" {
		return changed, nil
	}
	if kind == "bot" {
		user = 0
	}
	return changed, w.revokeRefresh(installation, kind, user, at)
}

// RevokeToken ends one token.
func (w *Writer) RevokeToken(token string, at time.Time) (bool, error) {
	result, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE hash = ? AND revoked_at IS NULL`, at.Unix(), HashToken(token))
	if err != nil {
		return false, err
	}
	changed, err := result.RowsAffected()
	return changed == 1, err
}

// TokenByValue is a token as it was given.
func (store *Store) TokenByValue(ctx context.Context, token string) (Token, error) {
	one, kept := Token{}, ""
	err := store.db.QueryRowContext(ctx, `SELECT kind, ifnull(app, ''), ifnull(installation, ''), ifnull(user, 0), scopes, revoked_at IS NOT NULL, ifnull(expires_at, 0), ifnull(function_run, '')
		FROM tokens WHERE hash = ?`, HashToken(token)).
		Scan(&one.Kind, &one.App, &one.Installation, &one.User, &kept, &one.Revoked, &one.Expires, &one.Function)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	one.Scopes = scopes(kept)
	return one, err
}

// AppTokens are the tokens that let an app open its own connection, by what
// is kept of them: how many stand.
func (store *Store) AppTokens(ctx context.Context, app string) (int, error) {
	count := 0
	err := store.db.QueryRowContext(ctx, `SELECT count(*) FROM tokens WHERE app = ? AND kind = 'app' AND revoked_at IS NULL`, app).Scan(&count)
	return count, err
}

// Grant is a person's yes to an app, waiting for the app to trade it for
// its tokens.
type Grant struct {
	App        string
	User       int64
	Workspace  string
	BotScopes  []string
	UserScopes []string
	Redirect   string
	// Channel is the one its incoming webhook posts in, 0 for none.
	Channel   int64
	CreatedAt int64
	// Challenge is a PKCE code challenge (S256) its code is traded with,
	// and Nonce what Sign in with Slack's id_token says back.
	Challenge, Nonce string
}

// KeepGrant keeps a person's yes under the code the app is handed.
func (w *Writer) KeepGrant(code string, one Grant) error {
	_, err := w.exec(`INSERT INTO oauth_grants (code_hash, app, user, workspace, scopes, user_scopes, redirect_uri, channel, created_at, code_challenge, nonce)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''), nullif(?, ''))`,
		HashToken(code), one.App, one.User, one.Workspace, strings.Join(one.BotScopes, ","), strings.Join(one.UserScopes, ","), one.Redirect, one.Channel, one.CreatedAt, one.Challenge, one.Nonce)
	return err
}

// TakeGrant is the yes a code is of, taken once.
func (w *Writer) TakeGrant(code string, at time.Time) (Grant, error) {
	one, bot, user := Grant{}, "", ""
	err := w.row(`UPDATE oauth_grants SET used_at = ? WHERE code_hash = ? AND used_at IS NULL
		RETURNING app, user, ifnull(workspace, ''), scopes, user_scopes, redirect_uri, channel, created_at, ifnull(code_challenge, ''), ifnull(nonce, '')`, at.Unix(), HashToken(code)).
		Scan(&one.App, &one.User, &one.Workspace, &bot, &user, &one.Redirect, &one.Channel, &one.CreatedAt, &one.Challenge, &one.Nonce)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	one.BotScopes, one.UserScopes = scopes(bot), scopes(user)
	return one, err
}

// Webhook is an address that posts in one conversation as an app.
type Webhook struct {
	ID, Installation string
	Conversation     int64
	CreatedBy        int64
	CreatedAt        int64
}

// AddWebhook keeps an incoming webhook under its address's secret.
func (w *Writer) AddWebhook(one Webhook, secret string) error {
	_, err := w.exec(`INSERT INTO incoming_webhooks (id, installation, conversation, token_hash, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		one.ID, one.Installation, one.Conversation, HashToken(secret), one.CreatedBy, one.CreatedAt)
	return err
}

// RevokeWebhook ends an incoming webhook.
func (w *Writer) RevokeWebhook(id string, at time.Time) error {
	_, err := w.exec(`UPDATE incoming_webhooks SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, at.Unix(), id)
	return err
}

// WebhookBySecret is the incoming webhook an address is of.
func (store *Store) WebhookBySecret(ctx context.Context, id, secret string) (Webhook, error) {
	one := Webhook{}
	err := store.db.QueryRowContext(ctx, `SELECT id, installation, conversation, ifnull(created_by, 0), created_at FROM incoming_webhooks
		WHERE id = ? AND token_hash = ? AND revoked_at IS NULL`, id, HashToken(secret)).Scan(&one.ID, &one.Installation, &one.Conversation, &one.CreatedBy, &one.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return one, ErrNotFound
	}
	return one, err
}

// Webhooks are an installation's.
func (store *Store) Webhooks(ctx context.Context, installation string) ([]Webhook, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, installation, conversation, ifnull(created_by, 0), created_at FROM incoming_webhooks
		WHERE installation = ? AND revoked_at IS NULL ORDER BY created_at`, installation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	webhooks := []Webhook{}
	for rows.Next() {
		one := Webhook{}
		if err := rows.Scan(&one.ID, &one.Installation, &one.Conversation, &one.CreatedBy, &one.CreatedAt); err != nil {
			return nil, err
		}
		webhooks = append(webhooks, one)
	}
	return webhooks, rows.Err()
}

// Delivery is something an app is told, waiting to reach it.
type Delivery struct {
	ID           int64
	Installation string
	EventID      string
	Payload      json.RawMessage
	Attempts     int
	NextAt       int64
	CreatedAt    int64
	LastError    string
}

// QueueDelivery keeps something to tell an app.
func (w *Writer) QueueDelivery(one Delivery) error {
	_, err := w.exec(`INSERT INTO event_deliveries (installation, event_id, payload, next_at, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		one.Installation, one.EventID, string(one.Payload), one.NextAt, one.CreatedAt)
	return err
}

// DueDeliveries are those whose time came, the oldest first.
func (store *Store) DueDeliveries(ctx context.Context, now time.Time, limit int) ([]Delivery, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT id, installation, event_id, payload, attempts, next_at, created_at, last_error FROM event_deliveries
		WHERE status = 'pending' AND next_at <= ? ORDER BY next_at, id LIMIT ?`, now.UnixMilli(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []Delivery{}
	for rows.Next() {
		one, payload := Delivery{}, ""
		if err := rows.Scan(&one.ID, &one.Installation, &one.EventID, &payload, &one.Attempts, &one.NextAt, &one.CreatedAt, &one.LastError); err != nil {
			return nil, err
		}
		one.Payload = json.RawMessage(payload)
		due = append(due, one)
	}
	return due, rows.Err()
}

// SettleDelivery keeps how telling an app went: it was told, it is told
// again later (next), or it is given up.
func (w *Writer) SettleDelivery(id int64, told bool, next int64, why string) error {
	status := "pending"
	if told {
		status = "delivered"
	} else if next == 0 {
		status = "failed"
	}
	_, err := w.exec(`UPDATE event_deliveries SET status = ?, attempts = attempts + 1, next_at = ?, last_error = ? WHERE id = ?`, status, next, why, id)
	return err
}

// stepSentLetGo lets what apps were told, and the windows they opened, be
// let go of by when they were made, and a window be found by its first.
const stepSentLetGo = `
CREATE INDEX event_deliveries_done ON event_deliveries(created_at) WHERE status != 'pending';
CREATE INDEX views_made ON views(created_at) WHERE kind != 'home';
CREATE INDEX views_root ON views(root_view) WHERE root_view IS NOT NULL;
`

// ForgetDeliveries lets go of what was told, or given up, before a time,
// at most most of them.
func (w *Writer) ForgetDeliveries(before time.Time, most int) (int, error) {
	result, err := w.exec(`DELETE FROM event_deliveries WHERE id IN (SELECT id FROM event_deliveries
		WHERE status != 'pending' AND created_at < ? LIMIT ?)`, before.UnixMilli(), most)
	if err != nil {
		return 0, err
	}
	gone, _ := result.RowsAffected()
	return int(gone), nil
}

// VerifyApp keeps the address an app proved its own.
func (w *Writer) VerifyApp(app, address string) error {
	_, err := w.exec(`UPDATE apps SET verified_url = ? WHERE id = ?`, address, app)
	return err
}

// TokenPeople are the people an installation may act for.
func (store *Store) TokenPeople(ctx context.Context, installation string) ([]User, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT DISTINCT u.pk, u.id FROM tokens AS t JOIN users AS u ON u.pk = t.user
		WHERE t.installation = ? AND t.kind = 'user' AND t.revoked_at IS NULL`, installation)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	people := []User{}
	for rows.Next() {
		one := User{}
		if err := rows.Scan(&one.PK, &one.ID); err != nil {
			return nil, err
		}
		people = append(people, one)
	}
	return people, rows.Err()
}

// AddConfigToken keeps a person's app configuration token, or its refresh
// token, of a workspace: it is no app's.
func (w *Writer) AddConfigToken(token, kind string, user int64, workspace string, expires int64, at time.Time) error {
	_, err := w.exec(`INSERT INTO tokens (hash, kind, user, scopes, created_at, expires_at) VALUES (?, ?, ?, ?, ?, nullif(?, 0))`,
		HashToken(token), kind, user, "config,workspace:"+workspace, at.Unix(), expires)
	return err
}

// RevokeConfigTokens ends a person's configuration tokens of a workspace.
func (w *Writer) RevokeConfigTokens(user int64, workspace string, at time.Time) error {
	_, err := w.exec(`UPDATE tokens SET revoked_at = ? WHERE user = ? AND app IS NULL AND kind IN ('config', 'refresh') AND scopes = ? AND revoked_at IS NULL`,
		at.Unix(), user, "config,workspace:"+workspace)
	return err
}
