package messenger

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Reminders that come again and again ("every weekday at 9am"):
// reminders.add with a recurrence — every day, on some days of the week
// (every other week too), on a day of the month or of the year. A person's
// own is a to-do of theirs each time it comes, on their activity as any
// to-do's reminder; a channel's is said there. Each keeps its hour in the
// zone it was set in, whatever the clocks there do; times that passed while
// the server was off come once.

// repeated is a recurrence as it is kept: with the hour it comes at.
type repeated struct {
	reminderRepeatWire
	Clock string `json:"clock"`
}

// weekdayNames are the days as a recurrence names them, by time.Weekday.
var weekdayNames = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

// repeatGiven reads how a reminder first due at a time comes again: nil for
// one that comes once.
func repeatGiven(call *slackapi.Call, at time.Time) (*repeated, error) {
	asked := reminderRepeatWire{}
	if given, err := structured(call, "recurrence", &asked); err != nil || !given {
		return nil, err
	}
	return repeatFrom(asked, at)
}

// repeatFrom checks a recurrence and fills in from its first time what it
// leaves unsaid.
func repeatFrom(asked reminderRepeatWire, at time.Time) (*repeated, error) {
	invalid := slackapi.Refuse("invalid_arguments")
	if asked.Zone != "" {
		zone, err := time.LoadLocation(asked.Zone)
		if err != nil || asked.Zone == "Local" {
			return nil, invalid
		}
		at = at.In(zone)
	}
	repeat := repeated{Clock: at.Format("15:04"), reminderRepeatWire: reminderRepeatWire{Frequency: asked.Frequency, Zone: at.Location().String()}}
	if asked.Interval < 0 || asked.Interval > 2 || asked.Interval == 2 && asked.Frequency != "weekly" {
		return nil, invalid
	}
	switch asked.Frequency {
	case "daily":
	case "weekly":
		if asked.Interval == 2 {
			repeat.Interval = 2
		}
		for day, name := range weekdayNames {
			if slices.ContainsFunc(asked.Weekdays, func(one string) bool { return strings.EqualFold(one, name) }) || len(asked.Weekdays) == 0 && day == int(at.Weekday()) {
				repeat.Weekdays = append(repeat.Weekdays, name)
			}
		}
		if len(repeat.Weekdays) == 0 || len(repeat.Weekdays) < len(asked.Weekdays) {
			return nil, invalid
		}
	case "monthly", "yearly":
		repeat.Day = cmp.Or(asked.Day, at.Day())
		if asked.Frequency == "yearly" {
			repeat.Month = cmp.Or(asked.Month, int(at.Month()))
		}
		if repeat.Day < 1 || repeat.Day > 31 || repeat.Month < 0 || repeat.Month > 12 {
			return nil, invalid
		}
	default:
		return nil, invalid
	}
	return &repeat, nil
}

// keptRepeat reads a recurrence kept; nil for none.
func keptRepeat(kept string) *repeated {
	repeat := repeated{}
	if kept == "" || json.Unmarshal([]byte(kept), &repeat) != nil {
		return nil
	}
	return &repeat
}

// kept is a recurrence as it is kept: "" for none.
func (repeat *repeated) kept() string {
	if repeat == nil {
		return ""
	}
	kept, _ := json.Marshal(repeat)
	return string(kept)
}

// wire is a recurrence as the API answers it; nil for none.
func (repeat *repeated) wire() *reminderRepeatWire {
	if repeat == nil {
		return nil
	}
	return &repeat.reminderRepeatWire
}

// next is when it comes after a time it came at, once now is past.
func (repeat *repeated) next(came, now time.Time) time.Time {
	zone, err := time.LoadLocation(repeat.Zone)
	if err != nil {
		zone = time.UTC
	}
	came = came.In(zone)
	minutes, _ := clockMinutes(repeat.Clock)
	on := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, minutes/60, minutes%60, 0, 0, zone)
	}
	// A month's day, or its last where it has none so late.
	in := func(year int, month time.Month) time.Time {
		return on(year, month, min(repeat.Day, time.Date(year, month+1, 0, 0, 0, 0, 0, zone).Day()))
	}
	year, month, day := came.Date()
	// Weeks begin on Monday.
	into := (int(came.Weekday()) + 6) % 7
	at := now
	// Bounded, whatever was kept: some hundreds of years of days.
	for step := 1; step < 200_000; step++ {
		switch repeat.Frequency {
		case "weekly":
			at = on(year, month, day+step)
			if !slices.Contains(repeat.Weekdays, weekdayNames[at.Weekday()]) || repeat.Interval == 2 && (into+step)/7%2 == 1 {
				continue
			}
		case "monthly":
			at = in(year, month+time.Month(step))
		case "yearly":
			at = in(year+step, time.Month(repeat.Month))
		default:
			at = on(year, month, day+step)
		}
		if at.After(now) && at.After(came) {
			return at
		}
	}
	return at
}

// repeatingAdd sets a person's own reminder that comes again and again.
func (w *web) repeatingAdd(ctx context.Context, call *slackapi.Call, me caller, at time.Time, repeat *repeated) (slackapi.Result, error) {
	text := strings.TrimSpace(arg(call, "text"))
	if text == "" {
		return nil, slackapi.Refuse("no_text")
	}
	if len([]rune(text)) > maxTodoTitle {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if !at.After(w.now()) {
		return nil, slackapi.Refuse("time_in_past")
	}
	id, err := ids.Named("Rm", 12)
	if err != nil {
		return nil, err
	}
	one := store.Reminder{ID: id, User: me.user.PK, Text: text, DueAt: at.Unix(), Repeat: repeat.kept()}
	if err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.AddReminder(one, w.now()) }); err != nil {
		return nil, err
	}
	return slackapi.Answer(reminderAnswer{Reminder: repeatingObject(one, me.user.ID)}), nil
}

// repeatingObject is a person's own reminder that comes again and again.
func repeatingObject(one store.Reminder, user string) reminderWire {
	repeat := keptRepeat(one.Repeat)
	return reminderWire{ID: one.ID, Creator: user, User: user, Text: one.Text, Time: one.DueAt, Recurring: repeat != nil, Recurrence: repeat.wire()}
}

// repeatingDue brings the people's own reminders whose time came.
func (w *web) repeatingDue(ctx context.Context, data *store.Store) {
	due, err := data.DueRepeating(ctx, w.now())
	if err != nil {
		return
	}
	for _, one := range due {
		repeat := keptRepeat(one.Repeat)
		if repeat == nil {
			continue
		}
		todo := "Td" + strings.TrimPrefix(one.ID, "Rm") + "R"
		next := repeat.next(time.Unix(one.DueAt, 0), w.now())
		if err := data.Write(ctx, func(writer *store.Writer) error { return writer.ReminderComes(one, todo, next.Unix(), w.now()) }); err != nil {
			continue
		}
		accounts, err := data.AccountsOf(ctx, []int64{one.User})
		if err != nil {
			continue
		}
		if made, err := data.TodoOf(ctx, one.User, todo); err == nil {
			w.live.Send([]string{accounts[one.User]}, realtime.Event(slackapi.Fields(todoChangedEventWire{Type: todoChangedEvent, Todo: todoObject(made, w.origin(), w.now())})))
		}
	}
}

// reminderDelete lets a reminder go that isn't a to-do: a channel's, by
// anyone in it, or one's own that comes again and again.
func (w *web) reminderDelete(ctx context.Context, me caller, id string) (slackapi.Result, error) {
	err := me.data.Write(ctx, func(writer *store.Writer) error { return writer.DropReminder(id, me.user.PK) })
	if errors.Is(err, store.ErrNotFound) {
		return w.channelReminderDelete(ctx, me, id)
	}
	return slackapi.Result{}, err
}
