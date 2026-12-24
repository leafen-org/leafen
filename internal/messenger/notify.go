package messenger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// How a conversation's notifications read in the Web API's prefs, by the
// membership's notify: everything (every new post), mention, nothing, or
// default (as the person's global setting).
var desktopWords = map[string]string{"all": "everything", "mentions": "mention", "nothing": "nothing", "default": "default"}

// mobileWords are how what phones hear of there reads, by the membership's
// mobile_level: "default" is what the person set for all.
var mobileWords = map[string]string{"": "default", "same": "same", "all": "everything", "mentions": "mention"}

// notificationPrefs writes how a person hears of their conversations as
// all_notifications_prefs (a JSON string): per channel its desktop setting,
// whether it is muted (and until when, for a short mute), and what they set
// for it alone.
func (w *web) notificationPrefs(ctx context.Context, me caller) (string, error) {
	prefs, err := me.data.NotifyPrefs(ctx, me.user.PK)
	if err != nil {
		return "", err
	}
	channels := map[string]channelNotificationsWire{}
	now := w.now()
	for _, pref := range prefs {
		one := channelNotificationsWire{Desktop: desktopWords[pref.Notify], Muted: pref.Muted(now)}
		if pref.MutedUntil > 1 && one.Muted {
			one.MutedUntil = pref.MutedUntil
		}
		if pref.DesktopPush.Valid {
			one.DesktopPush = &pref.DesktopPush.Bool
		}
		if pref.MobilePush.Valid {
			one.MobilePush = &pref.MobilePush.Bool
		}
		if pref.MobileLevel != "" {
			one.Mobile = mobileWords[pref.MobileLevel]
		}
		one.BadgeAll, one.NoBroadcasts, one.FollowThreads = pref.BadgeAll, !pref.Broadcasts, pref.FollowThreads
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
	encoded, err := json.Marshal(notificationPrefsWire{Channels: channels, Global: globalNotificationsWire{GlobalDesktop: global}})
	return string(encoded), err
}

// usersPrefsSetNotifications sets how the person hears of a conversation
// (channel_id): name "desktop" with everything, mention, nothing or default;
// name "muted" with true or false (until, unix seconds, makes a short mute);
// or, for it apart from their own settings, "desktop_push" and "mobile_push"
// (whether their computers and their phones hear of it) with true, false or
// default, "mobile" (what their phones hear of) with everything, mention,
// same or default, "badge_all" (its badge counts every new message),
// "broadcasts" (@channel, @here and @everyone call on them) and
// "follow_threads" (every thread in it is followed) with true or false. The
// last four start over as "desktop" is set.
// Their windows hear pref_change with the new all_notifications_prefs.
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
	var apart func(kept *store.NotifyApart)
	value := arg(call, "value")
	on, told := value == "true", value == "true" || value == "false"
	switch name := arg(call, "name"); name {
	case "desktop":
		kept, known := keptOf(desktopWords, value)
		if !known {
			return nil, slackapi.Refuse("invalid_value")
		}
		notify = kept
		// Choosing how to hear of it unmutes it.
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
	case "desktop_push", "mobile_push":
		if !told && value != "default" {
			return nil, slackapi.Refuse("invalid_value")
		}
		apart = func(kept *store.NotifyApart) {
			if name == "desktop_push" {
				kept.DesktopPush = sql.NullBool{Bool: on, Valid: told}
			} else {
				kept.MobilePush = sql.NullBool{Bool: on, Valid: told}
			}
		}
	case "mobile":
		level, known := keptOf(mobileWords, value)
		if !known {
			return nil, slackapi.Refuse("invalid_value")
		}
		apart = func(kept *store.NotifyApart) { kept.MobileLevel = level }
	case "badge_all", "broadcasts", "follow_threads":
		if !told {
			return nil, slackapi.Refuse("invalid_value")
		}
		apart = func(kept *store.NotifyApart) {
			switch name {
			case "badge_all":
				kept.BadgeAll = on
			case "broadcasts":
				kept.Broadcasts = on
			default:
				kept.FollowThreads = on
			}
		}
	default:
		return nil, slackapi.Refuse("invalid_name")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error {
		if apart == nil {
			return writer.SetNotify(channel.PK, me.user.PK, notify, muted)
		}
		kept, err := writer.NotifyApart(channel.PK, me.user.PK)
		if err != nil {
			return err
		}
		apart(&kept)
		return writer.SetNotifyApart(channel.PK, me.user.PK, kept)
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
	w.live.Send([]string{me.account.UserID}, prefChanged("all_notifications_prefs", prefs))
	return slackapi.Result{}, nil
}

// keptOf is what is kept for a word of the API's, and whether it is one.
func keptOf(words map[string]string, value string) (string, bool) {
	for kept, word := range words {
		if word == value {
			return kept, true
		}
	}
	return "", false
}
