package messenger

import (
	"cmp"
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
	// org installs it over the caller's whole organization, not in their
	// workspace.
	org bool
}

// install installs an app into the caller's workspace (or over their whole
// organization), or grants what is installed more, and gives it new tokens:
// its bot's, and the caller's when it acts for them. Installed again, the
// tokens it had go on beside them — whoever runs it isn't cut off as someone
// else lets it in —, its bot's for what it is granted now; a token is ended by
// renewing it, giving it up or taking the app out.
func (w *web) install(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, given grant) (store.Installation, map[string]string, error) {
	now := w.now()
	place := me.workspace
	one, err := me.data.InstallationIn(ctx, app.ID, me.workspace)
	if given.org {
		place = store.Workspace{Org: me.workspace.Org}
		one, err = me.data.OrgInstallation(ctx, app.ID, place.Org)
	}
	fresh := errors.Is(err, store.ErrNotFound)
	if err != nil && !fresh {
		return one, nil, err
	}
	if fresh {
		one = store.Installation{App: app.ID, Org: me.workspace.Org, Workspace: place.ID, InstalledBy: me.user.PK, InstalledAt: now.Unix()}
		if one.ID, err = ids.Named("In", 12); err != nil {
			return one, nil, err
		}
	}
	botID := ""
	if len(given.bot) > 0 && one.BotUser == 0 {
		// Installed again, its bot is the one it was: what it wrote stays its.
		if one.Bot, one.BotUser, err = me.data.FormerBot(ctx, app.ID, place); err != nil {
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
	// What its bot was granted before stands beside what it is granted now, as
	// long as the app still asks for it: let in again for less, or for a person
	// alone, it loses nothing it works by.
	one.BotScopes = append(slices.Clone(given.bot), slices.DeleteFunc(slices.Clone(one.BotScopes), func(scope string) bool {
		return slices.Contains(given.bot, scope) || !slices.Contains(manifest.OAuth.Scopes.Bot, scope)
	})...)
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
	part := tokenPart(cmp.Or(place.ID, place.Org))
	if len(given.bot) > 0 {
		tokens["bot"] = newSecret(prefix+"xoxb-"+part+"-", 24)
	}
	if len(given.user) > 0 {
		tokens["user"] = newSecret(prefix+"xoxp-"+part+"-", 24)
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
		if !fresh {
			if err := writer.Rescope(one.ID, one.BotScopes, one.UserScopes); err != nil {
				return err
			}
		}
		if token := tokens["bot"]; token != "" {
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
	if given.org {
		if err := w.coverInstalls(ctx, me, one, given); err != nil {
			return one, nil, err
		}
		w.sendToOrg(ctx, me, appsChangedTold())
	} else {
		w.sendToWorkspace(ctx, me, appsChangedTold())
	}
	if fresh {
		w.tellAppInstalled(ctx, me, app)
		// Already in other workspaces of the organization, it hears it may
		// now reach this one too (Slack's team_access_granted, an org-wide
		// app's).
		if all, err := me.data.Installations(ctx, app.Org, app.ID); err == nil && len(all) > 1 && !given.org {
			w.tellApp(ctx, one, map[string]any{"type": "team_access_granted", "team_ids": []string{me.workspace.ID}})
		}
	}
	return one, tokens, nil
}

// tokenPart is a workspace's ID inside its tokens, which says where one is
// from to whoever finds it.
func tokenPart(workspace string) string { return strings.ToLower(strings.TrimPrefix(workspace, "T")) }

// appsInstall installs an app as whoever looks after it asks, for what its
// manifest asks: its tokens are shown this once. One that may be installed
// over a whole organization (org_deploy_enabled) is, by an administrator of
// it, as is_enterprise_install asks — added to the workspaces team_ids
// names, up to five. One that asks for a webhook gets one in the channel named
// (channel).
func (w *web) appsInstall(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	org := flag(call, "is_enterprise_install")
	var teams []store.Workspace
	switch {
	case err != nil:
	case !org:
		err = w.mayInstall(ctx, me, app.ID, manifest.OAuth.Scopes.Bot, manifest.OAuth.Scopes.User)
	case !manifest.Settings.OrgDeploy:
		err = slackapi.Refuse("org_deploy_not_enabled")
	default:
		if _, err = w.orgAdmin(ctx, call); err == nil {
			teams, err = w.orgTeams(ctx, me, call, mostTeamsAtInstall)
		}
	}
	if err != nil {
		return nil, err
	}
	if len(manifest.OAuth.Scopes.Bot)+len(manifest.OAuth.Scopes.User) == 0 {
		return nil, slackapi.Refuse("no_scopes")
	}
	hooked := store.Channel{}
	if channel := arg(call, "channel"); channel != "" && slices.Contains(manifest.OAuth.Scopes.Bot, "incoming-webhook") {
		if hooked, _, err = w.hookChannel(ctx, me, channel, org); err != nil {
			return nil, err
		}
	}
	installed, tokens, err := w.install(ctx, me, app, manifest, grant{bot: manifest.OAuth.Scopes.Bot, user: manifest.OAuth.Scopes.User, org: org})
	if err == nil && len(teams) > 0 {
		err = w.changeTeams(ctx, me, installed, teams, true)
	}
	if err != nil {
		return nil, err
	}
	answer := appInstallAnswer{BotToken: tokens["bot"], UserToken: tokens["user"], IsEnterpriseInstall: org}
	if hooked.PK != 0 {
		hook, err := w.webhook(ctx, me, installed, hooked)
		if err != nil {
			return nil, err
		}
		answer.IncomingWebhook = &hook
	}
	// With token rotation, each with its refresh token.
	if bot, user := tokens["bot_refresh"], tokens["user_refresh"]; bot != "" || user != "" {
		answer.BotRefreshToken, answer.UserRefreshToken, answer.ExpiresIn = &bot, &user, int(rotationLife.Seconds())
	}
	return slackapi.Answer(answer), nil
}
