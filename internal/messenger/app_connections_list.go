package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// 환경설정 › 연결된 계정: the apps a person connected their account to through
// standardized sign-in (apps.userConnection.list, the messenger's own), and
// whether apps may ask them to connect at all (app_connections, on as it comes)
// — off, an app's ask and the Connect press are refused.

// userConnectionList is the caller's connected apps: each one's ID, name
// and icon, of those still installed where they are.
func (w *web) userConnectionList(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	ids, err := me.data.ConnectedApps(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	apps := []connectedAppWire{}
	for _, id := range ids {
		one, err := w.used(ctx, me, id)
		if err != nil {
			continue
		}
		apps = append(apps, connectedAppWire{AppID: one.app.ID, Name: one.app.Name, BotID: one.bot.ID})
	}
	return slackapi.Answer(connectedAppsAnswer{Apps: apps}), nil
}

// connectsApps refuses a connection for one who doesn't let apps connect.
func (w *web) connectsApps(ctx context.Context, me caller, user int64) error {
	prefs, err := me.data.Prefs(ctx, user)
	if err != nil {
		return err
	}
	if prefs["app_connections"] == "false" {
		return slackapi.Refuse("user_disallows_connections")
	}
	return nil
}
