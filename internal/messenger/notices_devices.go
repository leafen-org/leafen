package messenger

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/delivery"
	"leafen.org/leafen/internal/messenger/store"
)

// A notice's devices, by 환경설정 › 알림: a person's computers (browsers and
// Leafen's desktop app) hear of it at once, their phones as the person says —
// at once even while they use the messenger, as soon as they are no longer
// active on a screen (the default), or after some minutes of not being so —
// each kind only while it is turned on (데스크톱 알림, 모바일 알림), and a
// phone by its own level where the person set one (모바일 재정의) —, and what
// they set for one conversation goes before what they set for all. A notice for
// phones is an item of its own ("m:"), due when its wait is over; one sent
// anyway goes to every device at once.

// phoneNotice names a notice's item for the person's phones.
const phoneNotice = "m"

// phoneWaits are the minutes a person may have their phones wait for, of
// being away from a screen: "now" goes at once even while they are on one,
// "" as soon as they are not.
var phoneWaits = []string{"", "now", "1", "2", "5", "10", "15", "20", "30"}

// onDevices is a notice's items: the one for the person's computers, at
// once, and the one for their phones, due as they say.
func (service *Service) onDevices(ctx context.Context, data *store.Store, user int64, item delivery.Queued, now time.Time) ([]delivery.Queued, error) {
	prefs, err := data.Prefs(ctx, user)
	if err != nil {
		return nil, err
	}
	phone := item
	phone.ID = phoneNotice + strings.TrimPrefix(item.ID, "n")
	if minutes, err := strconv.Atoi(prefs["mobile_push_after"]); err == nil {
		phone.Due = now.Add(time.Duration(minutes) * time.Minute).UnixMilli()
	}
	return []delivery.Queued{item, phone}, nil
}

// quiet says the person hears of nothing of this notice on the kind of
// device it is for: where they hear of nothing, or, of a post that called on
// no one, where they hear of mentions alone — by their phones' own level when
// they set one, for that conversation or for all left at their default.
func quiet(state store.NoticeState, prefs map[string]string, phone, post bool) bool {
	level := state.Notify
	if level == "default" || level == "" {
		level = state.Default
		if phone && state.MobileLevel == "" && prefs["mobile_override"] == "true" && prefs["notify_mobile_level"] != "" {
			level = prefs["notify_mobile_level"]
		}
		if level == "" {
			level = "all"
		}
	}
	if phone && (state.MobileLevel == "all" || state.MobileLevel == "mentions") {
		level = state.MobileLevel
	}
	return level == "nothing" || post && level != "all"
}

// heard says a notice is one the person hears of at all: a reply in a
// thread (0 for none, or one of a conversation whose every thread they
// follow) only while they hear of thread replies — or where it names them —,
// and a huddle begun only while they hear of new huddles.
func heard(prefs map[string]string, message store.Stored, thread int64, person string) bool {
	if message.Subtype == huddleSubtype {
		return prefs["notify_huddles"] != "false"
	}
	if thread == 0 || prefs["notify_threads"] != "false" {
		return true
	}
	return person != "" && slices.ContainsFunc(mentionText.FindAllStringSubmatch(message.Text, -1), func(found []string) bool { return found[1] == person })
}

// pushOf is a push of someone a message called on; postPushOf of someone
// hearing of every post.
func (service *Service) pushOf(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Push, bool, error) {
	return service.devicePush(ctx, item, now, false)
}

func (service *Service) postPushOf(ctx context.Context, item delivery.Queued, now time.Time) (delivery.Push, bool, error) {
	return service.devicePush(ctx, item, now, true)
}

// noPreview is a notice's line where the person keeps messages' words out of
// their notifications (각 알림에 메시지 미리보기 포함, off).
var noPreview = map[string]string{"en": "New message", "ko": "새 메시지"}

func (service *Service) devicePush(ctx context.Context, item delivery.Queued, now time.Time, post bool) (delivery.Push, bool, error) {
	if strings.HasPrefix(item.ID, awayNotice+":") {
		return service.awayPush(ctx, item, now)
	}
	notice, goes, err := service.readNotice(ctx, item.ID, now, post)
	if err != nil || !goes {
		return delivery.Push{}, goes, err
	}
	_, conversation, _, anyway, _ := parseNoticeID(item.ID)
	prefs := notice.prefs
	push := delivery.Push{Title: notice.title, Body: notice.line, URL: notice.link, Tag: fmt.Sprintf("messenger-%d", conversation)}
	computers, phones, wait := prefs["notify_desktop"] != "false", prefs["notify_mobile"] != "false", prefs["mobile_push_after"]
	if notice.apart.DesktopPush.Valid {
		computers = notice.apart.DesktopPush.Bool
	}
	if notice.apart.MobilePush.Valid {
		phones = notice.apart.MobilePush.Bool
	}
	switch {
	case strings.HasPrefix(item.ID, phoneNotice+":"):
		if !phones || wait == "now" || anyway || service.onScreen(item.UserID, wait, now) {
			return delivery.Push{}, false, nil
		}
		push.Only = delivery.Phones
	case anyway || wait == "now":
		if !computers && !phones {
			return delivery.Push{}, false, nil
		}
		if !computers {
			push.Only = delivery.Phones
		} else if !phones {
			push.Only = delivery.Computers
		}
	case !computers:
		return delivery.Push{}, false, nil
	default:
		push.Only = delivery.Computers
	}
	if prefs["notify_preview"] == "false" && !notice.huddle {
		push.Body = noPreview[delivery.WrittenLanguage(notice.language)]
		if push.Body == "" {
			push.Body = noPreview["en"]
		}
		if !notice.alone {
			push.Body = notice.sender + ": " + push.Body
		}
	}
	push.Silent = prefs["mute_messages"] == "true" && !notice.huddle || prefs["mute_huddles"] == "true" && notice.huddle
	return push, true, nil
}

// onScreen says the person is on a screen of the messenger by the wait
// their phones have: active now, for "" — as soon as they are not —, or
// active within the minutes it names.
func (service *Service) onScreen(account, wait string, now time.Time) bool {
	service.mu.RLock()
	live := service.live
	service.mu.RUnlock()
	if live == nil {
		return false
	}
	standing := live.Standing(account)
	minutes, err := strconv.Atoi(wait)
	if err != nil {
		return standing.Active
	}
	return standing.Online && !standing.ManualAway && now.Sub(standing.LastActivity) < time.Duration(minutes)*time.Minute
}

// mailDue says whether a notice that called on someone goes by mail too, and
// when: as the person's account says of activity emails (설정 › 알림 ›
// 이메일 알림) — none while they are off; at once where they asked for them
// always; else a while later, still unread.
func (service *Service) mailDue(ctx context.Context, account string, now time.Time) (bool, int64, error) {
	service.mu.RLock()
	emails := service.emailNotices
	service.mu.RUnlock()
	if emails == nil {
		return true, now.Add(mailDelay).UnixMilli(), nil
	}
	on, always, err := emails(ctx, account)
	if err != nil || !on {
		return false, 0, err
	}
	if always {
		return true, now.UnixMilli(), nil
	}
	return true, now.Add(mailDelay).UnixMilli(), nil
}
