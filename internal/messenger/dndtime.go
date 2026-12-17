package messenger

import (
	"context"
	"strconv"
	"strings"
	"time"
)

// dndSchedule is when a person takes notifications, as Slack's working
// hours keep it (users.prefs): enabled or not; the days it holds — every
// day, or weekdays with Saturday and Sunday paused all day (Slack's
// default); notifications paused from Start to End each day ("17:00" to
// "09:00" by default: allowed 9 to 5), in their time zone.
type dndSchedule struct {
	Enabled    bool
	Weekdays   bool
	Start, End int // minutes after midnight
	Location   *time.Location
}

// scheduleFrom reads a person's schedule from their prefs, Slack's defaults
// where they set nothing.
func scheduleFrom(prefs map[string]string) dndSchedule {
	schedule := dndSchedule{Enabled: prefs["dnd_enabled"] != "false", Weekdays: prefs["dnd_days"] != "every_day",
		Start: 17 * 60, End: 9 * 60, Location: personZone(prefs, time.UTC)}
	if minutes, ok := clockMinutes(prefs["dnd_start_hour"]); ok {
		schedule.Start = minutes
	}
	if minutes, ok := clockMinutes(prefs["dnd_end_hour"]); ok {
		schedule.End = minutes
	}
	return schedule
}

// personZone is a person's time zone by their prefs, where their days begin and
// end; other for one whose screens haven't said it yet.
func personZone(prefs map[string]string, other *time.Location) *time.Location {
	if zone, err := time.LoadLocation(prefs["tz"]); prefs["tz"] != "" && err == nil {
		return zone
	}
	return other
}

// zoneOfCaller is the time zone of a caller's days.
func (w *web) zoneOfCaller(ctx context.Context, me caller) (*time.Location, error) {
	prefs, err := me.data.Prefs(ctx, me.user.PK)
	if err != nil {
		return nil, err
	}
	return personZone(prefs, w.now().Location()), nil
}

// clockMinutes reads "HH:MM" as minutes after midnight.
func clockMinutes(clock string) (int, bool) {
	hours, minutes, found := strings.Cut(clock, ":")
	h, err1 := strconv.Atoi(hours)
	m, err2 := strconv.Atoi(minutes)
	if !found || err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 || len(minutes) != 2 {
		return 0, false
	}
	return h*60 + m, true
}

// allowed are the stretches a schedule takes notifications in, around a
// time: each day it holds, from End to the next Start.
func (schedule dndSchedule) allowed(around time.Time) [][2]time.Time {
	local := around.In(schedule.Location)
	day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, schedule.Location)
	stretches := [][2]time.Time{}
	for offset := -1; offset <= 8; offset++ {
		date := day.AddDate(0, 0, offset)
		if schedule.Weekdays && (date.Weekday() == time.Saturday || date.Weekday() == time.Sunday) {
			continue
		}
		from := date.Add(time.Duration(schedule.End) * time.Minute)
		to := date.Add(time.Duration(schedule.Start) * time.Minute)
		if schedule.Start <= schedule.End {
			to = date.AddDate(0, 0, 1).Add(time.Duration(schedule.Start) * time.Minute)
		}
		stretches = append(stretches, [2]time.Time{from, to})
	}
	return stretches
}

// dndState is a person's Do Not Disturb as Slack's dnd.info says it: their
// schedule's next pause and its end, whether a pause holds now, and a snooze
// they chose (its end).
type dndState struct {
	Enabled             bool
	NextStart, NextEnd  time.Time
	Paused              bool
	Snoozed             bool
	SnoozeEnd           time.Time
	ScheduledPauseNow   bool
	ScheduledPauseUntil time.Time
}

// dndAt works out a person's Do Not Disturb at now: their schedule, a
// snooze until snoozeEnd, and a scheduled pause they ended until
// resumedUntil.
func dndAt(schedule dndSchedule, now, snoozeEnd, resumedUntil time.Time) dndState {
	state := dndState{Enabled: schedule.Enabled, Snoozed: snoozeEnd.After(now), SnoozeEnd: snoozeEnd}
	if schedule.Enabled {
		stretches := schedule.allowed(now)
		if resumedUntil.After(now) {
			stretches = append(stretches, [2]time.Time{now, resumedUntil})
		}
		// Joined where they touch, in order.
		for changed := true; changed; {
			changed = false
			for i := range stretches {
				for j := range stretches {
					if i != j && !stretches[j][0].After(stretches[i][1]) && !stretches[j][1].Before(stretches[i][0]) &&
						(stretches[j][0].Before(stretches[i][0]) || stretches[j][1].After(stretches[i][1])) {
						if stretches[j][0].Before(stretches[i][0]) {
							stretches[i][0] = stretches[j][0]
						}
						if stretches[j][1].After(stretches[i][1]) {
							stretches[i][1] = stretches[j][1]
						}
						changed = true
					}
				}
			}
		}
		var current, next *[2]time.Time
		for i := range stretches {
			one := &stretches[i]
			if !now.Before(one[0]) && now.Before(one[1]) {
				if current == nil || one[1].After(current[1]) {
					current = one
				}
			} else if one[0].After(now) && (next == nil || one[0].Before(next[0])) {
				next = one
			}
		}
		if current != nil {
			// Taking notifications: the pause starts where this stretch ends
			// and ends where the next begins.
			state.NextStart = current[1]
			for i := range stretches {
				if stretches[i][0].After(current[1]) && (state.NextEnd.IsZero() || stretches[i][0].Before(state.NextEnd)) {
					state.NextEnd = stretches[i][0]
				}
			}
		} else {
			state.ScheduledPauseNow = true
			if next != nil {
				state.ScheduledPauseUntil, state.NextEnd = next[0], next[0]
				state.NextStart = next[1]
			}
		}
	}
	state.Paused = state.Snoozed || state.ScheduledPauseNow
	return state
}
