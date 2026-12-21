package workflowdoc

import (
	"slices"
	"time"
)

var weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

// Next is when a schedule starts after a time; the zero time, without an
// error, when it doesn't any more.
func (trigger Trigger) Next(after time.Time) (time.Time, error) {
	zone, err := time.LoadLocation(trigger.Zone)
	if err != nil || trigger.Zone == "" {
		return time.Time{}, bad("", "invalid_trigger", "time zone %q", trigger.Zone)
	}
	start, err := time.ParseInLocation("2006-01-02T15:04", trigger.Start, zone)
	if err != nil {
		return time.Time{}, bad("", "invalid_trigger", "start %q", trigger.Start)
	}
	if trigger.Every == "weekly" && slices.ContainsFunc(trigger.Days, func(day string) bool { return !slices.Contains(weekdays, day) }) {
		return time.Time{}, bad("", "invalid_trigger", "days")
	}
	day := func(add int) time.Time {
		return time.Date(start.Year(), start.Month(), start.Day()+add, start.Hour(), start.Minute(), 0, 0, zone)
	}
	// The days from the start on, from the day before the one asked after.
	from := max(0, int(after.Sub(start).Hours()/24)-1)
	if after.IsZero() {
		from = 0
	}
	// Far enough for any rule's next day: a year's, from a day a short year
	// keeps on its last day of the month, comes within one.
	for add := from; add < from+800; add++ {
		at := day(add)
		if !at.After(after) {
			continue
		}
		on := false
		switch trigger.Every {
		case "", "once":
			if add > 0 {
				return time.Time{}, nil
			}
			on = true
		case "daily":
			on = true
		case "weekdays":
			on = at.Weekday() != time.Saturday && at.Weekday() != time.Sunday
		case "weekly":
			on = len(trigger.Days) == 0 && at.Weekday() == start.Weekday() || slices.Contains(trigger.Days, weekdays[at.Weekday()])
		case "monthly":
			// A month without the day has it on its last.
			last := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, zone).Day()
			on = at.Day() == min(start.Day(), last)
		case "yearly":
			// A year without the day (the 29th of February) has it on the
			// month's last, as a month without it does.
			last := time.Date(at.Year(), at.Month()+1, 0, 0, 0, 0, 0, zone).Day()
			on = at.Month() == start.Month() && at.Day() == min(start.Day(), last)
		default:
			return time.Time{}, bad("", "invalid_trigger", "every %q", trigger.Every)
		}
		if on {
			return at, nil
		}
	}
	return time.Time{}, nil
}
