package messenger

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Short token rotation, as Slack's oauth.v2.beginShortTokenRotation and
// completeShortTokenRotation: for tokens made before 2016 with a short
// secret. Every token the messenger makes has a long one, so each answers as
// Slack answers a long token: token_too_long, and no rotation to complete.

// oauthClient is the app a call's client credentials name (in the body or
// as basic auth).
func (w *web) oauthClient(ctx context.Context, call *slackapi.Call) (store.App, error) {
	data := w.service.Data()
	if data == nil {
		return store.App{}, slackapi.Refuse("service_unavailable")
	}
	client, secret := arg(call, "client_id"), arg(call, "client_secret")
	if call.Request != nil {
		if name, word, ok := call.Request.BasicAuth(); ok {
			client, secret = name, word
		}
	}
	if client == "" || secret == "" {
		return store.App{}, slackapi.Refuse("missing_argument")
	}
	app, err := data.AppByClient(ctx, client)
	if err != nil {
		return app, found(err, "invalid_client_id")
	}
	if !app.ProvedBy(secret) {
		return app, slackapi.Refuse("bad_client_secret")
	}
	return app, nil
}

func (w *web) beginShortRotation(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.oauthClient(ctx, call); err != nil {
		return nil, err
	}
	// The token to rotate is the call's own (Bearer or its token argument).
	if call.Given == "" {
		return nil, slackapi.Refuse("missing_argument")
	}
	return nil, slackapi.Refuse("token_too_long")
}

func (w *web) completeShortRotation(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	if _, err := w.oauthClient(ctx, call); err != nil {
		return nil, err
	}
	if call.Given == "" || arg(call, "new_token") == "" {
		return nil, slackapi.Refuse("missing_argument")
	}
	return nil, slackapi.Refuse("rotation_not_found")
}

// rotationLife is how long a rotating app's access token works, as Slack's.
const rotationLife = 12 * time.Hour

// rotate issues a rotating access token of what a refresh token or a
// long-lived token gives, and the refresh token for the next, in one write
// with the giving up of what it is for (first).
func (w *web) rotate(ctx context.Context, data *store.Store, of store.Token, bot bool, rotatedFrom string, first func(*store.Writer) error) (access, refresh string, err error) {
	installation, err := data.InstallationByID(ctx, of.Installation)
	if err != nil {
		return "", "", slackapi.Refuse("invalid_refresh_token")
	}
	place, err := w.workspaceOf(ctx, data, installation)
	if err != nil {
		return "", "", err
	}
	kind := "xoxp-"
	if bot {
		kind = "xoxb-"
	}
	access, refresh = newSecret("xoxe."+kind+tokenPart(place.ID)+"-", 24), newSecret("xoxe-1-", 32)
	now := w.now()
	kept := store.Token{Kind: "user", App: of.App, Installation: of.Installation, User: of.User, Scopes: of.Scopes, Expires: now.Add(rotationLife).Unix()}
	if bot {
		kept.Kind = "bot"
	}
	err = data.Write(ctx, func(writer *store.Writer) error {
		if first != nil {
			if err := first(writer); err != nil {
				return err
			}
		}
		if err := writer.AddToken(access, kept, now); err != nil {
			return err
		}
		return writer.AddRefreshToken(refresh, kept, bot, rotatedFrom, now)
	})
	return access, refresh, err
}

// rotationAnswer is what oauth.v2.access and oauth.v2.exchange answer with a
// rotating token, as Slack's.
func (w *web) rotationAnswer(ctx context.Context, data *store.Store, app store.App, of store.Token, bot bool, access, refresh string) (slackapi.Result, error) {
	installation, err := data.InstallationByID(ctx, of.Installation)
	if err != nil {
		return nil, err
	}
	place, err := w.workspaceOf(ctx, data, installation)
	if err != nil {
		return nil, err
	}
	result := slackapi.Result{"access_token": access, "token_type": "user", "scope": strings.Join(of.Scopes, ","), "app_id": app.ID,
		"team": map[string]any{"id": place.ID, "name": place.Name}, "enterprise": map[string]any{"id": place.Org}, "is_enterprise_install": false,
		"expires_in": int(rotationLife.Seconds()), "refresh_token": refresh}
	if bot {
		result["token_type"] = "bot"
		if people, err := data.PeopleByPK(ctx, place, []int64{installation.BotUser}); err == nil {
			result["bot_user_id"] = people[installation.BotUser].ID
		}
	} else if people, err := data.PeopleByPK(ctx, place, []int64{of.User}); err == nil {
		result["user_id"] = people[of.User].ID
	}
	return result, nil
}

// refreshAccess is oauth.v2.access's grant_type=refresh_token, by whichever
// method it is asked: the refresh token used once, by its app — proved by its
// secret — for a new pair; its first use also lets go the long-lived token it
// was exchanged for.
func (w *web) refreshAccess(ctx context.Context, call *slackapi.Call, app store.App, secret, unproved string) (slackapi.Result, error) {
	if !app.ProvedBy(secret) {
		return nil, slackapi.Refuse(unproved)
	}
	data := w.service.Data()
	given := arg(call, "refresh_token")
	if given == "" {
		return nil, slackapi.Refuse("missing_argument")
	}
	kept, err := data.RefreshByValue(ctx, given)
	if err != nil || kept.Token.App != app.ID {
		return nil, slackapi.Refuse("invalid_refresh_token")
	}
	if kept.AppLevel {
		return w.refreshAppLevel(ctx, data, app, given, kept)
	}
	access, refresh, err := w.rotate(ctx, data, kept.Token, kept.Bot, "", func(writer *store.Writer) error {
		if taken, err := writer.RevokeToken(given, w.now()); err != nil {
			return err
		} else if !taken {
			// Used a moment ago by another call.
			return slackapi.Refuse("invalid_refresh_token")
		}
		if kept.RotatedFrom != "" {
			return writer.RevokeTokenHash(kept.RotatedFrom, w.now())
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return w.rotationAnswer(ctx, data, app, kept.Token, kept.Bot, access, refresh)
}

// oauthExchange is oauth.v2.exchange: a rotating app's long-lived token —
// its bot's, a person's, or an app-level one — exchanged, once, for a
// rotating one and its refresh token.
func (w *web) oauthExchange(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	app, err := w.oauthClient(ctx, call)
	if err != nil {
		return nil, err
	}
	data := w.service.Data()
	legacy := call.Given
	if legacy == "" {
		legacy = arg(call, "token")
	}
	if legacy == "" {
		return nil, slackapi.Refuse("missing_argument")
	}
	manifest := appdoc.Manifest{}
	if json.Unmarshal([]byte(app.Manifest), &manifest) != nil {
		return nil, slackapi.Refuse("token_rotation_not_enabled")
	}
	kept, err := data.TokenByValue(ctx, legacy)
	switch {
	case err != nil || kept.App != app.ID:
		return nil, slackapi.Refuse("invalid_token")
	case kept.Revoked:
		return nil, slackapi.Refuse("token_revoked")
	case kept.Kind != "bot" && kept.Kind != "user" && kept.Kind != "app":
		return nil, slackapi.Refuse("not_allowed_token_type")
	case kept.Kind != "app" && !manifest.Settings.Rotation:
		return nil, slackapi.Refuse("token_rotation_not_enabled")
	case kept.Expires != 0:
		return nil, slackapi.Refuse("token_already_exchanged")
	}
	if done, err := data.Exchanged(ctx, legacy); err != nil {
		return nil, err
	} else if done {
		return nil, slackapi.Refuse("token_already_exchanged")
	}
	// An app's own long-lived token, as one that rotates its app-level tokens.
	if kept.Kind == "app" {
		return w.exchangeAppLevel(ctx, data, app, manifest, legacy, kept)
	}
	access, refresh, err := w.rotate(ctx, data, kept, kept.Kind == "bot", store.HashToken(legacy), nil)
	if err != nil {
		return nil, err
	}
	return w.rotationAnswer(ctx, data, app, kept, kept.Kind == "bot", access, refresh)
}
