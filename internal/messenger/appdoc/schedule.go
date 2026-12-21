package appdoc

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// Schedule is when a scheduled trigger starts its workflow, as Slack's: from
// a time on, once or again and again, until an end or a number of times.
type Schedule struct {
	Start string `json:"start_time"`
	// Zone is the time zone its days and hours are of, UTC for none.
	Zone      string     `json:"timezone,omitempty"`
	End       string     `json:"end_time,omitempty"`
	Count     int        `json:"occurrence_count,omitempty"`
	Frequency *Frequency `json:"frequency,omitempty"`
}

// Frequency is how it comes again: every so many hours, days, weeks (on some
// days), months (on its day, or the nth of a day of the week; -1 the last)
// or years.
type Frequency struct {
	Type  string   `json:"type"`
	Every int      `json:"repeats_every,omitempty"`
	Days  []string `json:"on_days,omitempty"`
	Week  int      `json:"on_week_num,omitempty"`
}

var dayNames = []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// zoneNamed is a time zone by its name, in whatever case it is written
// ("asia/kolkata"): where names are files, theirs alone is found.
func zoneNamed(name string) (*time.Location, error) {
	if name == "" {
		return time.UTC, nil
	}
	if zone, err := time.LoadLocation(name); err == nil {
		return zone, nil
	}
	cased, up := []byte(strings.ToLower(name)), true
	for at, letter := range cased {
		if up && letter >= 'a' && letter <= 'z' {
			cased[at] = letter - 'a' + 'A'
		}
		up = letter == '/' || letter == '_' || letter == '-'
	}
	return time.LoadLocation(string(cased))
}

func timeSaid(words string, zone *time.Location) (time.Time, error) {
	if at, err := time.Parse(time.RFC3339, words); err == nil {
		return at.In(zone), nil
	}
	for _, shape := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", time.DateOnly} {
		if at, err := time.ParseInLocation(shape, words, zone); err == nil {
			return at, nil
		}
	}
	return time.Time{}, errors.New("not a date and time")
}

// problem says what is wrong with a schedule, and where; "" for nothing.
func (schedule Schedule) problem() (pointer, why string) {
	zone, err := zoneNamed(schedule.Zone)
	if err != nil {
		return "/timezone", "Unknown time zone"
	}
	if _, err := timeSaid(schedule.Start, zone); err != nil {
		return "/start_time", "Must be an ISO 8601 date and time"
	}
	if schedule.End != "" {
		if _, err := timeSaid(schedule.End, zone); err != nil {
			return "/end_time", "Must be an ISO 8601 date and time"
		}
	}
	if schedule.Count < 0 {
		return "/occurrence_count", "Must be positive"
	}
	often := schedule.Frequency
	if often == nil {
		return "", ""
	}
	if !slices.Contains([]string{"once", "hourly", "daily", "weekly", "monthly", "yearly"}, often.Type) {
		return "/frequency/type", "Must be once, hourly, daily, weekly, monthly or yearly"
	}
	if often.Every < 0 || often.Every > 1000 {
		return "/frequency/repeats_every", "Must be 1 to 1000"
	}
	if slices.ContainsFunc(often.Days, func(day string) bool { return !slices.Contains(dayNames, day) }) {
		return "/frequency/on_days", "Must be days of the week"
	}
	if often.Week < -1 || often.Week > 4 {
		return "/frequency/on_week_num", "Must be 1 to 4, or -1"
	}
	return "", ""
}

// Next is the first time after one it starts; the zero time when it doesn't
// any more.
func (schedule Schedule) Next(after time.Time) time.Time {
	zone, err := zoneNamed(schedule.Zone)
	if err != nil {
		return time.Time{}
	}
	start, err := timeSaid(schedule.Start, zone)
	if err != nil {
		return time.Time{}
	}
	end := time.Time{}
	if schedule.End != "" {
		if end, err = timeSaid(schedule.End, zone); err != nil {
			return time.Time{}
		}
	}
	often := schedule.Frequency
	if often == nil || often.Type == "once" {
		if start.After(after) {
			return start
		}
		return time.Time{}
	}
	every := max(often.Every, 1)
	// Hours and days are as many as their number, so the ones long past are
	// passed over at once; the others are few enough to go through.
	turn, count := 0, 0
	if passed := after.Sub(start); passed > 0 && (often.Type == "hourly" || often.Type == "daily") {
		step := time.Hour
		if often.Type == "daily" {
			step = 24 * time.Hour
		}
		turn = max(0, int(passed/(step*time.Duration(every)))-2)
		count = turn
	}
	for tries := 0; tries < 20000; tries++ {
		for _, at := range often.times(start, turn, every) {
			if at.Before(start) {
				continue
			}
			if count++; schedule.Count > 0 && count > schedule.Count || !end.IsZero() && at.After(end) {
				return time.Time{}
			}
			if at.After(after) {
				return at
			}
		}
		turn++
	}
	return time.Time{}
}

// times are when its nth hour, day, week, month or year starts it, in
// order: a month or a year without the day, not at all.
func (often Frequency) times(start time.Time, turn, every int) []time.Time {
	clock := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, start.Hour(), start.Minute(), start.Second(), 0, start.Location())
	}
	year, month, day := start.Date()
	switch often.Type {
	case "hourly":
		return []time.Time{start.Add(time.Duration(turn*every) * time.Hour)}
	case "daily":
		return []time.Time{clock(year, month, day+turn*every)}
	case "weekly":
		times := []time.Time{}
		// From the Monday of the week it starts in.
		monday := day - (int(start.Weekday())+6)%7 + turn*every*7
		for add := range 7 {
			at := clock(year, month, monday+add)
			if len(often.Days) == 0 && at.Weekday() == start.Weekday() || slices.Contains(often.Days, dayNames[at.Weekday()]) {
				times = append(times, at)
			}
		}
		return times
	case "monthly":
		month += time.Month(turn * every)
		if len(often.Days) == 0 {
			if at := clock(year, month, day); at.Day() == day {
				return []time.Time{at}
			}
			return nil
		}
		week := often.Week
		if week == 0 {
			week = min((day-1)/7+1, 4)
		}
		on := slices.Index(dayNames, often.Days[0])
		if week == -1 {
			last := clock(year, month+1, 0)
			return []time.Time{clock(last.Year(), last.Month(), last.Day()-(int(last.Weekday())-on+7)%7)}
		}
		first := clock(year, month, 1)
		return []time.Time{clock(first.Year(), first.Month(), 1+(on-int(first.Weekday())+7)%7+(week-1)*7)}
	case "yearly":
		if at := clock(year+turn*every, month, day); at.Day() == day {
			return []time.Time{at}
		}
	}
	return nil
}
