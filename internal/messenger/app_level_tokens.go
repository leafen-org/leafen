package messenger

import (
	"context"
	"errors"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// An app's app-level tokens, made and listed on its Basic Information: each
// named and given only the scopes asked for, ten at most, shown once as it is
// made, revoked by name. An app that rotates its app-level tokens
// (settings.app_level_token_rotation_enabled) gets an access token that expires
// in twelve hours and a refresh token for the next, traded at oauth.v2.access
// as app_level tokens are; a long-lived one it held before can be exchanged for
// such a pair at oauth.v2.exchange. Beside them, what the settings also do to
// an app's tokens: revoking every OAuth token it was given, and whether its
// missed events are tried again for a day.

// appLevelScopes are the scopes an app-level token may be given.
var appLevelScopes = []string{"connections:write", "authorizations:read", "app_configurations:write"}

func (w *web) registerAppLevelTokens(api *slackapi.API) {
	api.Handle(appsTokensCreateMethod, changing(w.appsTokensCreate))
	api.Handle(appsTokensRevokeMethod, changing(w.appsTokensRevoke))
	api.Handle(appsTokensRevokeAllMethod, changing(w.appsTokensRevokeAll))
	api.Handle(appsSettingsUpdateMethod, changing(w.appsSettingsUpdate))
}

// appsTokensCreate gives an app an app-level token of a name and scopes,
// shown this once.
func (w *web) appsTokensCreate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, manifest, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(arg(call, "name"))
	if len([]rune(name)) > 255 {
		return nil, slackapi.Refuse("invalid_name")
	}
	asked := []string{}
	for _, scope := range strings.FieldsFunc(arg(call, "scopes"), func(letter rune) bool { return letter == ',' || letter == ' ' }) {
		if !slices.Contains(appLevelScopes, scope) {
			return nil, slackapi.Refuse("invalid_scope")
		}
		if !slices.Contains(asked, scope) {
			asked = append(asked, scope)
		}
	}
	// Asked for none, it does what an app's own token always did.
	if len(asked) == 0 {
		asked = []string{"connections:write", "authorizations:read"}
	}
	standing, err := me.data.AppLevelTokens(ctx, app.ID, w.now())
	if err != nil {
		return nil, err
	}
	if len(standing) >= store.MostAppLevelTokens {
		return nil, slackapi.Refuse("too_many_tokens")
	}
	now := w.now()
	if !manifest.Settings.AppTokenRotation {
		token := newSecret("xapp-1-"+app.ID+"-", 32)
		return slackapi.Answer(appLevelTokenMade{AppToken: token}), me.data.Write(ctx, func(writer *store.Writer) error {
			return errors.Join(writer.AddAppLevelToken(token, app.ID, name, asked, me.user.PK, "", 0, now), w.auditToken(writer, me, app, name, asked))
		})
	}
	access, refresh := newSecret("xoxe.xapp-1-"+app.ID+"-", 32), newSecret("xoxe-1-", 32)
	family := store.HashToken(access)
	made := appLevelTokenMade{AppToken: access, RefreshToken: refresh, ExpiresIn: int(rotationLife.Seconds())}
	return slackapi.Answer(made), me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddAppLevelToken(access, app.ID, name, asked, me.user.PK, family, now.Add(rotationLife).Unix(), now); err != nil {
			return err
		}
		return errors.Join(writer.AddAppLevelRefresh(refresh, app.ID, name, asked, me.user.PK, family, "", now), w.auditToken(writer, me, app, name, asked))
	})
}

func (w *web) auditToken(writer *store.Writer, me caller, app store.App, name string, scopes []string) error {
	return w.auditApp(writer, me, app, "app_level_token_created", map[string]any{"token_name": name, "scopes": scopes})
}

// appsTokensRevoke ends one of an app's app-level tokens, by the ID its
// settings list it under, with what rotates it.
func (w *web) appsTokensRevoke(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.appOverseen(ctx, call)
	if err != nil {
		return nil, err
	}
	revoked := false
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if revoked, err = writer.RevokeAppLevelToken(app.ID, arg(call, "token_id"), w.now()); err != nil || !revoked {
			return err
		}
		return w.auditApp(writer, me, app, "app_level_token_revoked", map[string]any{"token_id": arg(call, "token_id")})
	}); err != nil {
		return nil, err
	}
	if !revoked {
		return nil, slackapi.Refuse("token_not_found")
	}
	// What it opened ends with it: any other comes back by its own token.
	w.apps.dropSockets(app.ID, "refresh_requested")
	return slackapi.Result{}, nil
}

// appsTokensRevokeAll ends every OAuth token an app was given wherever it is
// installed: its bots' and the people's it acts for, and what refreshes them.
// It stays installed; it calls again once it is installed again, and each place
// it was is told (tokens_revoked).
func (w *web) appsTokensRevokeAll(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.appOverseen(ctx, call)
	if err != nil {
		return nil, err
	}
	installations, err := me.data.Installations(ctx, app.Org, app.ID)
	if err != nil {
		return nil, err
	}
	// Whom each place's tokens stood for, read before they go.
	told := map[string][]string{}
	for _, one := range installations {
		people, err := me.data.TokenPeople(ctx, one.ID)
		if err != nil {
			return nil, err
		}
		told[one.ID] = []string{}
		for _, person := range people {
			told[one.ID] = append(told[one.ID], person.ID)
		}
	}
	var places []string
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := mayOversee(writer.Standings(app.ID, me.user.PK)); err != nil {
			return err
		}
		if places, err = writer.RevokeAppOAuthTokens(app.ID, w.now()); err != nil {
			return err
		}
		return w.auditApp(writer, me, app, "app_tokens_revoked", nil)
	}); err != nil {
		return nil, err
	}
	for _, one := range installations {
		if !slices.Contains(places, one.ID) {
			continue
		}
		bots := []string{}
		if one.BotUser != 0 {
			if people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{one.BotUser}); err == nil {
				bots = append(bots, people[one.BotUser].ID)
			}
		}
		w.tellApp(ctx, one, map[string]any{"type": "tokens_revoked", "tokens": map[string]any{"oauth": told[one.ID], "bot": bots}})
	}
	return slackapi.Result{}, nil
}

// appsSettingsUpdate changes what an app's settings keep apart from its
// manifest: whether its missed events are tried again for a day, and the
// addresses its OAuth tokens may be used from (app_token_ips.go).
func (w *web) appsSettingsUpdate(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, app, _, err := w.app(ctx, call)
	if err != nil {
		return nil, err
	}
	_, delayed := call.Args["delayed_events"]
	_, listed := call.Args["ip_ranges"]
	if !delayed && !listed {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	changed, on, ranges := appSettingsChanged{}, flag(call, "delayed_events"), []string(nil)
	if listed {
		if ranges, err = tokenRanges(arg(call, "ip_ranges")); err != nil {
			return nil, err
		}
		changed.IPRanges = ranges
	}
	if delayed {
		changed.DelayedEvents = &on
	}
	return slackapi.Answer(changed), me.data.Write(ctx, func(writer *store.Writer) error {
		if delayed {
			if err := writer.SetDelayedEvents(app.ID, on); err != nil {
				return err
			}
		}
		if listed {
			return writer.SetTokenIPs(app.ID, ranges)
		}
		return nil
	})
}

// appLevelInfo adds to an app as its settings read it its app-level tokens,
// how many people have let it in, whether its missed events are tried
// again for a day and the addresses its OAuth tokens may be used from.
func (w *web) appLevelInfo(ctx context.Context, me caller, app store.App, object *appObjectWire) error {
	standing, err := me.data.AppLevelTokens(ctx, app.ID, w.now())
	if err != nil {
		return err
	}
	makers := []int64{}
	for _, one := range standing {
		makers = append(makers, one.MadeBy)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, makers)
	if err != nil {
		return err
	}
	lines := []appLevelTokenWire{}
	for _, one := range standing {
		lines = append(lines, appLevelTokenWire{ID: one.ID, Name: one.Name, Scopes: filled(one.Scopes), Created: one.CreatedAt, CreatedBy: people[one.MadeBy].ID,
			IsRotating: one.Rotating})
	}
	held := len(standing)
	object.AppTokens, object.AppLevelTokens = &held, lines
	authed, err := me.data.AuthedUsers(ctx, app.ID)
	if err != nil {
		return err
	}
	delayed, err := me.data.DelayedEvents(ctx, app.ID)
	if err != nil {
		return err
	}
	object.AuthedUsers, object.DelayedEvents = &authed, &delayed
	object.IPRanges, err = me.data.TokenIPs(ctx, app.ID)
	return err
}

// appLevelCaller is a call made with an app-level token: as its app, with
// the scopes it was given. One made before tokens were given scopes of
// their own does what every app-level token did then.
func (w *web) appLevelCaller(ctx context.Context, data *store.Store, token string, kept store.Token, found *slackapi.Token) (*slackapi.Token, error) {
	named, _, _, err := data.AppLevelToken(ctx, token)
	if err != nil {
		return nil, err
	}
	if !named {
		for _, scope := range []string{"connections:write", "authorizations:read"} {
			found.Scopes[scope] = true
		}
	}
	found.As = appCaller{data: data, app: kept.App}
	return found, nil
}

// rotateAppLevel issues the next access token of an app-level token's
// family and the refresh token after it, in one write with what it is for
// (first), answered as Slack's oauth.v2.access answers app_level tokens.
func (w *web) rotateAppLevel(ctx context.Context, data *store.Store, app store.App, name, family string, maker int64, scopes []string, rotatedFrom string,
	first func(*store.Writer) error) (slackapi.Result, error) {
	access, refresh, now := newSecret("xoxe.xapp-1-"+app.ID+"-", 32), newSecret("xoxe-1-", 32), w.now()
	if err := data.Write(ctx, func(writer *store.Writer) error {
		if first != nil {
			if err := first(writer); err != nil {
				return err
			}
		}
		if err := writer.AddAppLevelToken(access, app.ID, name, scopes, maker, family, now.Add(rotationLife).Unix(), now); err != nil {
			return err
		}
		return writer.AddAppLevelRefresh(refresh, app.ID, name, scopes, maker, family, rotatedFrom, now)
	}); err != nil {
		return nil, err
	}
	return slackapi.Result{"access_token": access, "token_type": "app_level", "expires_in": int(rotationLife.Seconds()), "refresh_token": refresh,
		"scope": strings.Join(scopes, ","), "app_id": app.ID}, nil
}

// exchangeAppLevel trades an app's long-lived app-level token, once, for an
// expiring one and its refresh token, when the app rotates them; the
// long-lived one goes as the refresh token is first used. One made before
// tokens had scopes of their own keeps what it could do.
func (w *web) exchangeAppLevel(ctx context.Context, data *store.Store, app store.App, manifest appdoc.Manifest, legacy string, kept store.Token) (slackapi.Result, error) {
	if !manifest.Settings.AppTokenRotation {
		return nil, slackapi.Refuse("token_rotation_not_enabled")
	}
	named, name, family, err := data.AppLevelToken(ctx, legacy)
	if err != nil {
		return nil, slackapi.Refuse("invalid_token")
	}
	scopes := kept.Scopes
	if !named {
		scopes = []string{"connections:write", "authorizations:read"}
	}
	return w.rotateAppLevel(ctx, data, app, name, family, kept.User, scopes, store.HashToken(legacy), nil)
}

// refreshAppLevel is oauth.v2.access's refresh_token grant for an
// app-level token's family: the refresh token used once for the next pair,
// its first use also letting go the long-lived token it was exchanged for.
func (w *web) refreshAppLevel(ctx context.Context, data *store.Store, app store.App, given string, kept store.Refresh) (slackapi.Result, error) {
	_, name, family, err := data.AppLevelToken(ctx, given)
	if err != nil {
		return nil, slackapi.Refuse("invalid_refresh_token")
	}
	return w.rotateAppLevel(ctx, data, app, name, family, kept.Token.User, kept.Token.Scopes, "", func(writer *store.Writer) error {
		if taken, err := writer.RevokeToken(given, w.now()); err != nil {
			return err
		} else if !taken {
			return slackapi.Refuse("invalid_refresh_token")
		}
		if kept.RotatedFrom != "" {
			return writer.RevokeTokenHash(kept.RotatedFrom, w.now())
		}
		return nil
	})
}
