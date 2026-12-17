package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// How a conversation's notifications read in Slack's prefs, by the
// membership's notify: everything (every new post), mention, nothing, or
// default (as the person's global setting).
var desktopWords = map[string]string{"all": "everything", "mentions": "mention", "nothing": "nothing", "default": "default"}

// notificationPrefs writes how a person hears of their conversations as
// Slack's all_notifications_prefs (a JSON string): per channel its desktop
// setting and whether it is muted (and until when, for a short mute).
func (w *web) notificationPrefs(ctx context.Context, me caller) (string, error) {
	prefs, err := me.data.NotifyPrefs(ctx, me.user.PK)
	if err != nil {
		return "", err
	}
	channels := map[string]map[string]any{}
	now := w.now()
	for _, pref := range prefs {
		one := map[string]any{"desktop": desktopWords[pref.Notify], "muted": pref.Muted(now)}
		if pref.MutedUntil > 1 && pref.Muted(now) {
			one["muted_until"] = pref.MutedUntil
		}
		channels[pref.ID] = one
	}
	kept, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return "", err
	}
	global := map[string]string{"all": "everything", "mentions": "mentions_dms", "nothing": "nothing"}[kept["notify_default"]]
	if global == "" {
		global = "everything"
	}
	encoded, err := json.Marshal(map[string]any{"channels": channels, "global": map[string]any{"global_desktop": global}})
	return string(encoded), err
}

// usersPrefsSetNotifications sets how the person hears of a conversation
// (channel_id), as Slack's client does: name "desktop" with everything,
// mention, nothing or default; or name "muted" with true or false (until,
// unix seconds, makes a short mute). Their windows hear pref_change with
// the new all_notifications_prefs.
func (w *web) usersPrefsSetNotifications(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	call.Args["channel"] = arg(call, "channel_id")
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	notify, muted := "", int64(-1)
	value := arg(call, "value")
	switch arg(call, "name") {
	case "desktop":
		for kept, word := range desktopWords {
			if word == value {
				notify = kept
			}
		}
		if notify == "" {
			return nil, slackapi.Refuse("invalid_value")
		}
		// Choosing how to hear of it unmutes it, as Slack's menu does.
		muted = 0
	case "muted":
		switch value {
		case "false":
			muted = 0
		case "true":
			muted = 1
			if until := arg(call, "until"); until != "" {
				at, err := strconv.ParseInt(until, 10, 64)
				if err != nil || at <= w.now().Unix() {
					return nil, slackapi.Refuse("invalid_until")
				}
				muted = at
			}
		default:
			return nil, slackapi.Refuse("invalid_value")
		}
	default:
		return nil, slackapi.Refuse("invalid_name")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		return writer.SetNotify(channel.PK, me.user.PK, notify, muted)
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("not_in_channel")
	}
	if err != nil {
		return nil, err
	}
	prefs, err := w.notificationPrefs(ctx, me)
	if err != nil {
		return nil, err
	}
	w.live.Send([]string{me.account.UserID}, realtime.Event{"type": "pref_change", "name": "all_notifications_prefs", "value": prefs})
	return slackapi.Result{}, nil
}
