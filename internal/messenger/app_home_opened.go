package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/store"
)

// tellHomeOpened tells an app someone opened its home (app_home_opened), as
// Slack's: which tab, what it drew there last (view), and the channel — the
// person's direct messages with the app, had, or opened with the home.
func (w *web) tellHomeOpened(ctx context.Context, me caller, one heardBy, asked string, view any) {
	if asBot, _ := one.manifest.Hears("app_home_opened"); !asBot {
		return
	}
	tab := "home"
	if asked == "messages" {
		tab = "messages"
	}
	event := realtime.Event{"type": "app_home_opened", "user": me.user.ID, "tab": tab, "event_ts": store.TS(w.now().UnixMicro())}
	if view != nil {
		event["view"] = view
	}
	if one.installation.BotUser != 0 {
		if direct, err := w.directBetween(ctx, me, one.installation.BotUser); err == nil {
			event["channel"] = direct.ID
		}
	}
	w.apps.tell(ctx, one, event, one.bot.ID, true)
}
