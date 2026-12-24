package messenger

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Reminders for a whole channel ("/remind #channel what when"): reminders.add
// takes the channel (the messenger's own argument — the Web API's method knows
// only people), keeps it, and the channel gets the setter's line, the Web API's
// reminder_add, written once in the setter's language — for apps and wherever
// words alone are read — and told whole in its metadata, so each reader's
// screen says it in their own; reminders.list with the channel lists what is to
// come there, and reminders.delete lets one go.

// reminderAddSubtype is the line a channel gets when a reminder is set for it.
const reminderAddSubtype = "reminder_add"

func (w *web) channelReminderAdd(ctx context.Context, call *slackapi.Call, me caller, at time.Time, repeat *repeated) (slackapi.Result, error) {
	channel, err := w.placeToPost(ctx, me, call)
	if err != nil {
		return nil, err
	}
	// A channel's: no direct message's.
	if channel.Kind != "public" && channel.Kind != "private" {
		return nil, slackapi.Refuse("channel_not_found")
	}
	// The line is this server's bot's to say, and another server's channel has
	// its own.
	if _, elsewhere := w.hostElsewhere(ctx, me.data, channel); elsewhere {
		return nil, slackapi.Refuse("channel_kept_elsewhere")
	}
	text := strings.TrimSpace(arg(call, "text"))
	if text == "" {
		return nil, slackapi.Refuse("no_text")
	}
	// Said twice in the channel, as it is set and as it comes: a call its
	// setter may not make there is its words in both.
	said := saying{text: text}
	if seen, err := w.maySay(ctx, me, channel, &said); err != nil {
		return nil, err
	} else if seen.hidden {
		return nil, w.refuseCaught(ctx, me, seen)
	}
	text = said.text
	if !at.After(w.now()) {
		return nil, slackapi.Refuse("time_in_past")
	}
	id, err := ids.Named("Rm", 12)
	if err != nil {
		return nil, err
	}
	one := store.ChannelReminder{ID: id, Conversation: channel.PK, User: me.user.PK, Text: text, DueAt: at.Unix(), CreatedAt: w.now().Unix(), Repeat: repeat.kept()}
	line := reminderSetLine(w.callerLanguage(ctx, me), text, at, w.now().In(at.Location()), repeat)
	event, _ := json.Marshal(map[string]any{"event_type": reminderSetEvent,
		"event_payload": reminderSetWire{Text: text, Time: at.Unix(), Zone: at.Location().String(), Recurrence: repeat.wire()}})
	metadata, _ := json.Marshal(map[string]string{"event": string(event)})
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.AddChannelReminder(one); err != nil {
			return err
		}
		ts, err = writer.Post(store.Message{Conversation: channel.PK, User: me.user.PK, Subtype: reminderAddSubtype, Text: line, Metadata: string(metadata), At: w.now()})
		return err
	}); err != nil {
		return nil, err
	}
	w.sendMessage(ctx, me, channel, map[string]any{"type": "message", "subtype": reminderAddSubtype, "user": me.user.ID, "text": line, "ts": store.TS(ts),
		"metadata": json.RawMessage(event)})
	return slackapi.Answer(reminderAnswer{Reminder: channelReminderObject(one, me.user.ID, channel.ID)}), nil
}

// channelReminderObject is a channel's reminder: whom it reminds is "".
func channelReminderObject(one store.ChannelReminder, creator, channel string) reminderWire {
	repeat := keptRepeat(one.Repeat)
	return reminderWire{ID: one.ID, Creator: creator, Channel: channel, Text: one.Text, Time: one.DueAt, Recurring: repeat != nil, Recurrence: repeat.wire()}
}

// channelRemindersList are the reminders to come in a channel the caller
// is in, soonest first.
func (w *web) channelRemindersList(ctx context.Context, call *slackapi.Call, me caller) (slackapi.Result, error) {
	channel, err := w.conversation(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if !channel.IsMember {
		return nil, slackapi.Refuse("not_in_channel")
	}
	found, err := me.data.ChannelReminders(ctx, channel.PK, 0)
	if err != nil {
		return nil, err
	}
	setters := []int64{}
	for _, one := range found {
		setters = append(setters, one.User)
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, setters)
	if err != nil {
		return nil, err
	}
	reminders := []reminderWire{}
	for _, one := range found {
		reminders = append(reminders, channelReminderObject(one, people[one.User].ID, channel.ID))
	}
	return slackapi.Answer(remindersListAnswer{Reminders: reminders}), nil
}

// channelReminderDelete lets a channel's reminder go: anyone in the channel
// may.
func (w *web) channelReminderDelete(ctx context.Context, me caller, id string) (slackapi.Result, error) {
	one, err := me.data.ChannelReminderByID(ctx, id)
	if err != nil {
		return nil, found(err, "not_found")
	}
	channel, err := me.data.ChannelByPK(ctx, me.user.PK, one.Conversation)
	if err != nil || !channel.IsMember {
		return nil, slackapi.Refuse("not_found")
	}
	err = me.data.Write(ctx, func(writer *store.Writer) error { return writer.DropChannelReminder(id, one.Conversation) })
	if errors.Is(err, store.ErrNotFound) {
		return nil, slackapi.Refuse("not_found")
	}
	return slackapi.Result{}, err
}

// callerLanguage is the language the caller reads Leafen in: ko or en.
func (w *web) callerLanguage(ctx context.Context, me caller) string {
	if w.service.language != nil {
		if said, err := w.service.language(ctx, me.account.UserID); err == nil && strings.HasPrefix(said, "ko") {
			return "ko"
		}
	}
	return "en"
}

// reminderSetLine is a channel's line for a reminder set there, after the
// setter's name: " 이 채널의 리마인더를 설정했습니다. “…” · 오늘 오전 7:29
// (한국 표준시)", the words the screens say it in.
func reminderSetLine(language, text string, at, now time.Time, repeat *repeated) string {
	zone, when := zoneName(language, at), whenWords(language, at, now, repeat)
	if language == "ko" {
		return fmt.Sprintf(" 이 채널의 리마인더를 설정했습니다. “%s” · %s (%s)", text, when, zone)
	}
	return fmt.Sprintf(" set a reminder for this channel, “%s”: %s (%s).", text, when, zone)
}

// koWeekdays are the days of the week in Korean, by time.Weekday.
var koWeekdays = []string{"일요일", "월요일", "화요일", "수요일", "목요일", "금요일", "토요일"}

// whenWords says when a reminder comes, or how it comes again and again.
func whenWords(language string, at, now time.Time, repeat *repeated) string {
	ko, clock := language == "ko", at.Format("3:04PM")
	if ko {
		clock = koClock(at)
	}
	if repeat == nil {
		if ko {
			return dayWord(language, at, now) + " " + clock
		}
		return "at " + clock + " " + dayWord(language, at, now)
	}
	often := map[string]string{"daily": "every day", "monthly": fmt.Sprintf("on day %d of every month", repeat.Day), "yearly": "every year on " + at.Format("January 2")}[repeat.Frequency]
	if ko {
		often = map[string]string{"daily": "매일", "monthly": fmt.Sprintf("매달 %d일", repeat.Day), "yearly": fmt.Sprintf("매년 %d월 %d일", at.Month(), at.Day())}[repeat.Frequency]
	}
	if repeat.Frequency == "weekly" {
		days := []string{}
		for day, name := range weekdayNames {
			if slices.Contains(repeat.Weekdays, name) && ko {
				days = append(days, koWeekdays[day])
			} else if slices.Contains(repeat.Weekdays, name) {
				days = append(days, time.Weekday(day).String())
			}
		}
		switch workdays := slices.Equal(repeat.Weekdays, weekdayNames[1:6]); {
		case workdays && repeat.Interval < 2 && ko:
			often = "평일마다"
		case workdays && repeat.Interval < 2:
			often = "every weekday"
		case ko && repeat.Interval == 2:
			often = dayWord(language, at, now) + "부터 격주 " + strings.Join(days, ", ")
		case ko:
			often = "매주 " + strings.Join(days, ", ")
		case repeat.Interval == 2:
			often = "every other " + strings.Join(days, ", ") + " from " + at.Format("January 2")
		default:
			often = "every " + strings.Join(days, ", ")
		}
	}
	if ko {
		return often + " " + clock
	}
	return often + " at " + clock
}

// dayWord says a reminder's day from now: today, tomorrow, or its date.
func dayWord(language string, at, now time.Time) string {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	switch int(day(at).Sub(day(now)).Hours() / 24) {
	case 0:
		return map[string]string{"ko": "오늘", "en": "today"}[language]
	case 1:
		return map[string]string{"ko": "내일", "en": "tomorrow"}[language]
	}
	another := at.Year() != now.Year()
	if language == "ko" {
		date := fmt.Sprintf("%d월 %d일 %s", at.Month(), at.Day(), koWeekdays[at.Weekday()])
		if another {
			return fmt.Sprintf("%d년 %s", at.Year(), date)
		}
		return date
	}
	if another {
		return "on " + at.Format("Monday, January 2, 2006")
	}
	return "on " + at.Format("Monday, January 2")
}

// koClock is a time of day as Korean says it: 오전 7:29.
func koClock(at time.Time) string {
	half := "오전"
	if at.Hour() >= 12 {
		half = "오후"
	}
	hour := at.Hour() % 12
	if hour == 0 {
		hour = 12
	}
	return fmt.Sprintf("%s %d:%02d", half, hour, at.Minute())
}

// zoneNames are the long names of the zones most of Leafen's people keep,
// in Korean and English; any other is said by its offset.
var zoneNames = map[string][2]string{
	"Asia/Seoul": {"한국 표준시", "Korea Standard Time"}, "Asia/Tokyo": {"일본 표준시", "Japan Standard Time"},
	"Asia/Shanghai": {"중국 표준시", "China Standard Time"}, "Asia/Singapore": {"싱가포르 표준시", "Singapore Standard Time"},
	"Asia/Kolkata": {"인도 표준시", "India Standard Time"}, "UTC": {"협정 세계시", "Coordinated Universal Time"},
	"Europe/London": {"영국 시간", "British Time"}, "Europe/Paris": {"중부 유럽 시간", "Central European Time"},
	"Europe/Berlin": {"중부 유럽 시간", "Central European Time"}, "America/New_York": {"미 동부 시간", "Eastern Time"},
	"America/Chicago": {"미 중부 시간", "Central Time"}, "America/Denver": {"미 산지 시간", "Mountain Time"},
	"America/Los_Angeles": {"미 태평양 시간", "Pacific Time"}, "Australia/Sydney": {"오스트레일리아 동부 시간", "Australian Eastern Time"},
}

func zoneName(language string, at time.Time) string {
	if names, ok := zoneNames[at.Location().String()]; ok {
		if language == "ko" {
			return names[0]
		}
		return names[1]
	}
	_, offset := at.Zone()
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	return fmt.Sprintf("GMT%s%02d:%02d", sign, offset/3600, offset%3600/60)
}

// What the lines of a channel's reminders are, in their metadata: one set
// there (a reminderSetWire), and one come, with its words (text) — for each
// reader's screen to say in their own language.
const (
	reminderSetEvent  = "reminder_set"
	reminderCameEvent = "slack_system.reminders.posted_in_channel"
)

// reminderFiredLine is the bot's line when a channel's reminder comes, in the
// setter's language: "리마인더: synthetic channel check".
func reminderFiredLine(language, text string) string {
	if language == "ko" {
		return "리마인더: " + text
	}
	return "Reminder: " + text
}

// channelRemindersDue posts the conversations' reminders whose time came:
// the bot's line in the conversation, in the words of the one who set it. One
// that comes once is let go; one that comes again and again waits for its next
// time.
func (w *web) channelRemindersDue(ctx context.Context, data *store.Store) {
	due, err := data.DueChannelReminders(ctx, w.now())
	if err != nil {
		return
	}
	for _, one := range due {
		channel, err := data.ChannelByPK(ctx, one.User, one.Conversation)
		language := "en"
		if err == nil && w.service.language != nil {
			if people, err := data.PeopleByPK(ctx, store.Workspace{Org: channel.Org}, []int64{one.User}); err == nil {
				if said, err := w.service.language(ctx, people[one.User].AccountID); err == nil && strings.HasPrefix(said, "ko") {
					language = "ko"
				}
			}
		}
		// It calls whom the one who set it may call there now.
		repeat, gone := keptRepeat(one.Repeat), channel.PK == 0 || channel.Archived
		said := saying{text: one.Text}
		if !gone {
			if me, here, err := w.asScheduled(ctx, data, channel, one.User); err != nil {
				continue
			} else if here {
				if err := w.uncalled(ctx, me, channel, &said); err != nil {
					continue
				}
			}
		}
		text := reminderFiredLine(language, said.text)
		blocks, _ := json.Marshal([]map[string]any{{"type": "rich_text", "elements": []map[string]any{
			{"type": "rich_text_section", "elements": []map[string]any{{"type": "text", "text": text}}}}}})
		event, _ := json.Marshal(map[string]any{"event_type": reminderCameEvent, "event_payload": map[string]string{"text": said.text}})
		metadata, _ := json.Marshal(map[string]string{"slackbot": "1", "event": string(event)})
		var ts int64
		if err := data.Write(ctx, func(writer *store.Writer) error {
			if repeat != nil && !gone {
				if err := writer.PutOffChannelReminder(one.ID, repeat.next(time.Unix(one.DueAt, 0), w.now()).Unix()); err != nil {
					return err
				}
			} else if err := writer.DropChannelReminder(one.ID, one.Conversation); err != nil {
				return err
			}
			if gone {
				// One whose channel is gone or archived is let go unsaid.
				return nil
			}
			ts, err = writer.Post(store.Message{Conversation: one.Conversation, Text: text, Blocks: string(blocks), Metadata: string(metadata), At: w.now()})
			return err
		}); err != nil || ts == 0 {
			continue
		}
		if stored, err := data.Message(ctx, one.Conversation, ts); err == nil {
			w.sendMessage(ctx, caller{data: data}, channel, messageObject(stored, nil, ""))
		}
	}
}
