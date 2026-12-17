package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Installing an app: what a yes gives it, its bot and its tokens, and taking
// it out again.

// grant is what a yes to an app gives it: its bot's scopes, and those it
// has to act for whoever said yes.
type grant struct {
	bot, user []string
}

// install installs an app into the caller's workspace, or grants what is
// installed more, and gives it new tokens: its bot's, and the caller's when
// it acts for them.
func (w *web) install(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, given grant) (store.Installation, map[string]string, error) {
	now := w.now()
	one, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	fresh := errors.Is(err, store.ErrNotFound)
	if err != nil && !fresh {
		return one, nil, err
	}
	if fresh {
		one = store.Installation{App: app.ID, Org: me.workspace.Org, Workspace: me.workspace.ID, InstalledBy: me.user.PK, InstalledAt: now.Unix()}
		if one.ID, err = ids.Named("In", 12); err != nil {
			return one, nil, err
		}
	}
	botID := ""
	if len(given.bot) > 0 && one.BotUser == 0 {
		// Installed again, its bot is the one it was: what it wrote stays its.
		if one.Bot, one.BotUser, err = me.data.FormerBot(ctx, app.ID, me.workspace); err != nil {
			return one, nil, err
		}
	}
	if len(given.bot) > 0 && one.BotUser == 0 {
		if one.Bot, err = ids.New(ids.Bot); err != nil {
			return one, nil, err
		}
		if botID, err = ids.New(ids.User); err != nil {
			return one, nil, err
		}
	}
	one.BotScopes = given.bot
	for _, scope := range given.user {
		if !slices.Contains(one.UserScopes, scope) {
			one.UserScopes = append(one.UserScopes, scope)
		}
	}
	tokens := map[string]string{}
	// With token rotation, tokens that expire and a refresh token for each.
	rotating, expires := manifest.Settings.Rotation, int64(0)
	prefix := ""
	if rotating {
		prefix, expires = "xoxe.", now.Add(rotationLife).Unix()
	}
	if len(given.bot) > 0 {
		tokens["bot"] = newSecret(prefix+"xoxb-"+tokenPart(me.workspace.ID)+"-", 24)
	}
	if len(given.user) > 0 {
		tokens["user"] = newSecret(prefix+"xoxp-"+tokenPart(me.workspace.ID)+"-", 24)
	}
	icon, err := me.data.AppIcon(ctx, app.ID)
	if err != nil {
		return one, nil, err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if botID != "" {
			if one.BotUser, err = writer.NewBot(botID, app.Org, manifest.BotName(), now); err != nil {
				return err
			}
			// A new bot wears the app's own picture (apps.icon.set).
			if icon != "" {
				if _, err := writer.SetPhoto(one.BotUser, app.Org, icon, now); err != nil {
					return err
				}
			}
		}
		if err := writer.Install(one, manifest.BotName()); err != nil {
			return err
		}
		if token := tokens["bot"]; token != "" {
			if err := writer.RevokeTokens(one.ID, "bot", 0, now); err != nil {
				return err
			}
			kept := store.Token{Kind: "bot", App: app.ID, Installation: one.ID, Scopes: one.BotScopes, Expires: expires}
			if err := writer.AddToken(token, kept, now); err != nil {
				return err
			}
			if rotating {
				tokens["bot_refresh"] = newSecret("xoxe-1-", 32)
				if err := writer.AddRefreshToken(tokens["bot_refresh"], kept, true, "", now); err != nil {
					return err
				}
			}
		}
		if token := tokens["user"]; token != "" {
			if err := writer.RevokeTokens(one.ID, "user", me.user.PK, now); err != nil {
				return err
			}
			kept := store.Token{Kind: "user", App: app.ID, Installation: one.ID, User: me.user.PK, Scopes: given.user, Expires: expires}
			if err := writer.AddToken(token, kept, now); err != nil {
				return err
			}
			if rotating {
				tokens["user_refresh"] = newSecret("xoxe-1-", 32)
				if err := writer.AddRefreshToken(tokens["user_refresh"], kept, false, "", now); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return one, nil, err
	}
	w.apps.forget()
	if one.BotUser != 0 {
		if _, err := w.personChanged(ctx, me, one.BotUser); err != nil {
			return one, nil, err
		}
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		return w.audit(writer, me, "app_installed", map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}, map[string]any{"bot_scopes": given.bot, "user_scopes": given.user})
	}); err != nil {
		return one, nil, err
	}
	w.sendToWorkspace(ctx, me, map[string]any{"type": "apps_changed"})
	if fresh {
		w.tellAppInstalled(ctx, me, app)
		// Already in other workspaces of the organization, it hears it may
		// now reach this one too (Slack's team_access_granted, an org-wide
		// app's).
		if all, err := me.data.Installations(ctx, app.Org, app.ID); err == nil && len(all) > 1 {
			w.tellApp(ctx, one, map[string]any{"type": "team_access_granted", "team_ids": []string{me.workspace.ID}})
		}
	}
	return one, tokens, nil
}

// tokenPart is a workspace's ID inside its tokens, which says where one is
// from to whoever finds it.
func tokenPart(workspace string) string { return strings.ToLower(strings.TrimPrefix(workspace, "T")) }

// appsInstall installs an app as whoever looks after it asks, for what its
// manifest asks: its tokens are shown this once.
func (w *web) appsInstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err == nil {
		err = w.mayInstall(ctx, me, app.ID, askedScopes(manifest))
	}
	if err != nil {
		return nil, err
	}
	if len(manifest.OAuth.Scopes.Bot)+len(manifest.OAuth.Scopes.User) == 0 {
		return nil, slackapi.Refuse("no_scopes")
	}
	_, tokens, err := w.install(ctx, me, app, manifest, grant{bot: manifest.OAuth.Scopes.Bot, user: manifest.OAuth.Scopes.User})
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{"bot_token": tokens["bot"], "user_token": tokens["user"]}
	// With token rotation, each with its refresh token.
	if tokens["bot_refresh"] != "" || tokens["user_refresh"] != "" {
		result["bot_refresh_token"], result["user_refresh_token"], result["expires_in"] = tokens["bot_refresh"], tokens["user_refresh"], int(rotationLife.Seconds())
	}
	return result, nil
}

// appsRemove takes an app out of the workspace, as whoever looks after it or
// an admin may.
func (w *web) appsRemove(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	installation, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if err != nil {
		return nil, found(err, "app_not_installed")
	}
	return slackapi.Result{}, w.uninstall(ctx, me, installation)
}

func (w *web) uninstall(ctx context.Context, me caller, installation store.Installation) error {
	// As Slack's: its tokens are revoked, then it is uninstalled.
	w.tellRevoked(ctx, me, installation, true, nil)
	// Taken out of one workspace of an organization it stays in elsewhere,
	// it hears so (Slack's app_uninstalled_team, an org-wide app's) — and no
	// app_uninstalled, which says it is gone everywhere.
	stays := false
	if all, err := me.data.Installations(ctx, installation.Org, installation.App); err == nil && len(all) > 1 {
		stays = true
		w.tellApp(ctx, installation, map[string]any{"type": "app_uninstalled_team", "team_id": installation.Workspace})
		// Where it stays, it hears its access to that workspace is gone
		// (Slack's team_access_revoked).
		for _, other := range all {
			if other.ID != installation.ID {
				w.tellApp(ctx, other, map[string]any{"type": "team_access_revoked", "team_ids": []string{installation.Workspace}})
				break
			}
		}
	}
	if !stays {
		w.tellApp(ctx, installation, map[string]any{"type": "app_uninstalled"})
	}
	// The record names the app as the others do, so the audit log says which.
	app, err := me.data.AppByID(ctx, installation.App)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.Uninstall(installation.ID, w.now()); err != nil {
			return err
		}
		return w.audit(writer, me, "app_uninstalled", map[string]any{"type": "app", "app": map[string]any{"id": installation.App, "name": app.Name}}, nil)
	}); err != nil {
		return err
	}
	w.apps.forget()
	w.sendToWorkspace(ctx, me, map[string]any{"type": "apps_changed"})
	return nil
}
