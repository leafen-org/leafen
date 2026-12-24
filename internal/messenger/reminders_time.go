package messenger

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackapi"
)

// When a reminder is for, as reminders.add takes it from a program: Unix
// seconds, seconds from now, or a few plain words of English, those the Web API
// names among them ("in 15 minutes", "tomorrow", "at 3:30pm", "on Tuesday",
// "next week", "every Thursday"). What a person writes after "/remind" their
// screen reads itself (messenger-web/src/remindWhen.ts), and gives as seconds.

var (
	// later is some time from now.
	later = regexp.MustCompile(`^in (\d{1,4}|an?) (minute|hour|day|week)s?$|^(\d{1,4}) (minute|hour|day|week)s?$`)
	// clockSaid is a time of day after the day it is on, or alone: the day is
	// the fewest words that leave a time, so none ends in "at".
	clockSaid = regexp.MustCompile(`^(?:(.+?) )??(?:at (\d{1,2})(?::(\d{2}))? ?(am|pm)?|(\d{1,2})(?::(\d{2}))? ?(am|pm))$`)
	// weekdaySaid is a day of the week, coming or every week's.
	weekdaySaid = regexp.MustCompile(`^(?:(on|every) )?(sunday|monday|tuesday|wednesday|thursday|friday|saturday)$`)
)

// timeGiven is when a call's reminder is for, and how it comes again.
func (w *web) timeGiven(ctx context.Context, me caller, call *slackapi.Call, zone *time.Location) (time.Time, *repeated, error) {
	// A day alone is at the time the person set for reminders.
	usual := 9 * 60
	if prefs, err := me.data.Prefs(ctx, me.user.PK); err == nil {
		if minutes, set := clockMinutes(prefs["reminder_time"]); set {
			usual = minutes
		}
	}
	at, often, ok := timeSaid(arg(call, "time"), w.now().In(zone), usual)
	if !ok {
		return at, nil, slackapi.Refuse("cannot_parse")
	}
	repeat, err := repeatGiven(call, at)
	if err == nil && repeat == nil && often != nil {
		repeat, err = repeatFrom(*often, at)
	}
	return at, repeat, err
}

// timeSaid reads when a reminder is for, from now on; a day alone is at the
// usual minutes after midnight. Words that aren't all known are none.
func timeSaid(said string, now time.Time, usual int) (time.Time, *reminderRepeatWire, bool) {
	said = strings.Join(strings.Fields(strings.ToLower(said)), " ")
	if said == "" {
		return now, nil, false
	}
	if number, err := strconv.ParseInt(said, 10, 64); err == nil && number > 0 {
		if number <= 86400 {
			return now.Add(time.Duration(number) * time.Second), nil, true
		}
		return time.Unix(number, 0).In(now.Location()), nil, true
	}
	day, minutes := said, usual
	if found := clockSaid.FindStringSubmatch(said); found != nil {
		hour, minute, half := found[2]+found[5], found[3]+found[6], found[4]+found[7]
		hours, _ := strconv.Atoi(hour)
		past, _ := strconv.Atoi(minute)
		if hours > 23 || past > 59 || half != "" && (hours > 12 || hours == 0) {
			return now, nil, false
		}
		if half != "" {
			hours %= 12
		}
		if half == "pm" {
			hours += 12
		}
		day, minutes = found[1], hours*60+past
	} else if found := later.FindStringSubmatch(said); found != nil {
		count, err := strconv.Atoi(found[1] + found[3])
		if err != nil {
			count = 1
		}
		switch found[2] + found[4] {
		case "minute":
			return now.Add(time.Duration(count) * time.Minute), nil, true
		case "hour":
			return now.Add(time.Duration(count) * time.Hour), nil, true
		case "week":
			count *= 7
		}
		return onDay(now, count, usual), nil, true
	}
	// The first day from one on that is one of these, its time still to come.
	first := func(from int, days ...string) time.Time {
		for step := from; ; step++ {
			at := onDay(now, step, minutes)
			if !at.After(now) {
				continue
			}
			for _, name := range days {
				if weekdayNames[at.Weekday()] == name {
					return at
				}
			}
		}
	}
	switch day {
	case "":
		return first(0, weekdayNames...), nil, true
	case "today":
		return onDay(now, 0, minutes), nil, true
	case "tomorrow":
		return onDay(now, 1, minutes), nil, true
	case "next week":
		return first(1, "monday"), nil, true
	case "every day", "daily":
		return first(0, weekdayNames...), &reminderRepeatWire{Frequency: "daily"}, true
	case "every weekday":
		return first(0, weekdayNames[1:6]...), &reminderRepeatWire{Frequency: "weekly", Weekdays: weekdayNames[1:6]}, true
	}
	found := weekdaySaid.FindStringSubmatch(day)
	if found == nil {
		return now, nil, false
	}
	if found[1] == "every" {
		return first(0, found[2]), &reminderRepeatWire{Frequency: "weekly", Weekdays: found[2:3]}, true
	}
	return first(1, found[2]), nil, true
}

// onDay is a time some days from now, at minutes after its midnight.
func onDay(now time.Time, days, minutes int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()+days, minutes/60, minutes%60, 0, 0, now.Location())
}
