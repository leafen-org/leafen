package app

import (
	"strconv"
	"strings"
	"time"
)

// A reminder on a date mention is the number of minutes before the date it
// fires, or a timed date's "on its day" (dateReminderOnItsDay). A date
// without a time is reminded from 9:00 that day, so it only takes whole days
// before.
var (
	timedReminderMinutes  = []int{0, 5, 10, 15, 30, 60, 120, 1440, 2880}
	allDayReminderMinutes = []int{0, 1440, 2880, 10080}
)

const allDayReminderHour = 9

// dateReminderOnItsDay is a timed date's reminder at 9:00 on its day, as
// the "@" menu's "리마인더 받기" sets one ("@내일 오전 9:00 ⏰", its date
// window's reminder "당일", not among the choices it lists, still ringing on
// that day when the time is changed). A date
// alone's "0" is the same ring.
const dateReminderOnItsDay = "day"

func dateMentionHasTime(date string) bool {
	return strings.ContainsAny(strings.TrimSpace(date), "T ")
}

func validDateMentionReminder(date, reminder string) bool {
	if reminder == "" {
		return true
	}
	if reminder == dateReminderOnItsDay {
		return dateMentionHasTime(date)
	}
	minutes, err := strconv.Atoi(reminder)
	if err != nil || strconv.Itoa(minutes) != reminder {
		return false
	}
	allowed := allDayReminderMinutes
	if dateMentionHasTime(date) {
		allowed = timedReminderMinutes
	}
	for _, candidate := range allowed {
		if candidate == minutes {
			return true
		}
	}
	return false
}

// dateMentionReminderDue is when a reminder fires. A date with an offset is
// absolute; otherwise the time zone it is given places it — the mention's,
// else its setter's — and the server's stands in where neither has one, as a
// person's clock does (personZoneLocation).
func dateMentionReminderDue(date, timeZone, reminder string) (time.Time, bool) {
	if !validDateMentionReminder(date, reminder) {
		return time.Time{}, false
	}
	onItsDay := reminder == dateReminderOnItsDay
	minutes, err := strconv.Atoi(reminder)
	if onItsDay {
		minutes, err = 0, nil
	}
	if err != nil {
		return time.Time{}, false
	}
	location := personZoneLocation(strings.TrimSpace(timeZone))
	date = strings.Replace(strings.TrimSpace(date), " ", "T", 1)
	var anchor time.Time
	if !dateMentionHasTime(date) {
		day, err := time.ParseInLocation("2006-01-02", date, location)
		if err != nil {
			return time.Time{}, false
		}
		anchor = day.Add(allDayReminderHour * time.Hour)
	} else if parsed, err := time.Parse(time.RFC3339Nano, date); err == nil {
		// A time written with its zone's offset there (as the screen writes one, dateTextOnZone)
		// reminds on that zone's clock, its 9:00 too on a day across a summer-time switch.
		anchor = parsed
		if _, written := parsed.Zone(); written == zoneOffsetAt(parsed, location) {
			anchor = parsed.In(location)
		}
	} else {
		parsed, err := time.ParseInLocation("2006-01-02T15:04:05.999", date, location)
		if err != nil {
			if parsed, err = time.ParseInLocation("2006-01-02T15:04", date, location); err != nil {
				return time.Time{}, false
			}
		}
		anchor = parsed
	}
	// A timed date's reminders a day or more ahead, and its "on its day",
	// ring at 9:00 on their day ("(오전 9:00) 1일 전" of a 16:00 date too); the
	// web keeps the same rule
	// (dateReminders.ts).
	if dateMentionHasTime(date) && (minutes >= 1440 || onItsDay) {
		anchor = time.Date(anchor.Year(), anchor.Month(), anchor.Day(), allDayReminderHour, 0, 0, 0, anchor.Location())
	}
	return anchor.Add(-time.Duration(minutes) * time.Minute), true
}

// zoneOffsetAt is a zone's offset from UTC at a moment, in seconds.
func zoneOffsetAt(at time.Time, location *time.Location) int {
	_, offset := at.In(location).Zone()
	return offset
}
