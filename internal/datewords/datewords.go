// Package datewords writes a date for whoever reads it, in each of Leafen's
// languages: a day, a moment, and what lies between two of them, as the
// screens write them, which ask the browser's Intl. What each language's
// writing is stands in a table taken from Intl's own answers, and what is said
// of the days around today in the screens' words (scripts/generate-date-words.mjs).
//
// A time is said as the clock it is given on reads it: put it on the reader's
// first (time.Time.In).
package datewords

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed tables.generated.json
var tablesFile []byte

//go:embed words.generated.json
var wordsFile []byte

// Style is how much of a date is written, by the names Intl's dateStyle has:
// Full with its day of the week, Long with the month's whole name, Medium with
// its short one, Short in figures — each as the language has it.
type Style string

const (
	Full   Style = "full"
	Long   Style = "long"
	Medium Style = "medium"
	Short  Style = "short"
)

// Known says whether a style is one of them.
func (style Style) Known() bool {
	return style == Full || style == Long || style == Medium || style == Short
}

// Dates are dates as one language writes them.
type Dates struct {
	language string
	table    table
	words    words
}

// table is how a language writes dates. The pattern of two of them has each
// part of the later marked.
type table struct {
	Names [][]string `json:"names"`
	// Apart is what stands between two dates written whole.
	Apart  string `json:"apart"`
	Full   way    `json:"full"`
	Long   way    `json:"long"`
	Medium way    `json:"medium"`
	Short  way    `json:"short"`
	// Clock is a time of day as the language's own clock has it, Twelve on a
	// clock of twelve hours, and Clocks two times.
	Clock  pattern `json:"clock"`
	Twelve pattern `json:"twelve"`
	Clocks times   `json:"clocks"`
	// Whole and Time are a day and a time as the pages' screens ask for them, by
	// their parts: a few languages write a style of one otherwise.
	Whole pattern `json:"whole"`
	Time  pattern `json:"time"`
	// Month is a month short, as beside a day, and Weekday a day's whole name.
	Month   pattern `json:"month"`
	Weekday pattern `json:"weekday"`
	// Era is how many years before ours the language's count from.
	Era int `json:"era"`
}

// way is how a date of one style is written.
type way struct {
	Day pattern `json:"day"`
	// Days are two days, by what is the greatest thing apart in them.
	Days struct {
		Day   pattern `json:"d"`
		Month pattern `json:"M"`
		Year  pattern `json:"y"`
	} `json:"days"`
	Moment  pattern `json:"moment"`
	Moments pattern `json:"moments"`
	// Times are two times of one day.
	Times times `json:"times"`
}

// times are two times of one day, by what is the greatest thing apart in
// them: which half of the day it is only on a clock of twelve hours.
type times struct {
	Half   pattern `json:"a"`
	Hour   pattern `json:"h"`
	Minute pattern `json:"m"`
}

// words are what the screens' own words say of the days around today, and
// where they put a chosen 12-hour clock's half of the day: "first", "after",
// or "" for where the language itself has it.
type words struct {
	Today     string `json:"today"`
	Yesterday string `json:"yesterday"`
	Tomorrow  string `json:"tomorrow"`
	Next      string `json:"next"`
	Last      string `json:"last"`
	Period    string `json:"period"`
}

const english = "en"

// kept are the languages asked for so far: a server speaks few of them.
var kept sync.Map

var read = sync.OnceValue(func() (all struct {
	tables, words map[string]json.RawMessage
}) {
	for file, into := range map[*[]byte]*map[string]json.RawMessage{&tablesFile: &all.tables, &wordsFile: &all.words} {
		held := struct {
			Languages map[string]json.RawMessage `json:"languages"`
		}{}
		if err := json.Unmarshal(*file, &held); err != nil {
			panic(fmt.Sprintf("datewords: %v", err))
		}
		*into = held.Languages
	}
	return all
})

// In are dates as a language of Leafen's writes them, by its code
// (appwords.LanguageOf); as English does for any other.
func In(language string) *Dates {
	if held, done := kept.Load(language); done {
		return held.(*Dates)
	}
	all := read()
	raw, speaks := all.tables[language]
	if !speaks {
		return In(english)
	}
	dates := &Dates{language: language}
	for _, err := range []error{json.Unmarshal(raw, &dates.table), json.Unmarshal(all.words[language], &dates.words)} {
		if err != nil {
			panic(fmt.Sprintf("datewords: %s: %v", language, err))
		}
	}
	held, _ := kept.LoadOrStore(language, dates)
	return held.(*Dates)
}

func (dates *Dates) way(style Style) *way {
	switch style {
	case Full:
		return &dates.table.Full
	case Medium:
		return &dates.table.Medium
	case Short:
		return &dates.table.Short
	}
	return &dates.table.Long
}

// Day is a day: "January 12, 2027".
func (dates *Dates) Day(day time.Time, style Style) string {
	return dates.said(dates.way(style).Day, day, day)
}

// Days are from one day to another, both among them: "January 12 – 14, 2027".
func (dates *Dates) Days(from, to time.Time, style Style) string {
	between := dates.way(style).Days
	switch {
	case from.Year() != to.Year():
		return dates.said(between.Year, from, to)
	case from.Month() != to.Month():
		return dates.said(between.Month, from, to)
	case from.Day() != to.Day():
		return dates.said(between.Day, from, to)
	}
	return dates.Day(from, style)
}

// Moment is a day and a time: "January 12, 2027 at 10:00 AM".
func (dates *Dates) Moment(at time.Time, style Style) string {
	return dates.said(dates.way(style).Moment, at, at)
}

// Moments are from one time to another: on one day the day once, "January 12,
// 2027, 10:00 – 10:30 AM", and otherwise each whole.
func (dates *Dates) Moments(from, to time.Time, style Style) string {
	switch {
	case !sameDay(from, to):
		return dates.said(dates.way(style).Moments, from, to)
	case sameMinute(from, to):
		return dates.Moment(from, style)
	}
	return dates.said(dates.way(style).Times.of(from, to), from, to)
}

// Clock is a time of day on the language's own clock: "10:00 AM", "10:00".
func (dates *Dates) Clock(at time.Time) string { return dates.said(dates.table.Clock, at, at) }

// Whole is a day as a page shows it, with its year: "January 12, 2027".
func (dates *Dates) Whole(day time.Time) string { return dates.said(dates.table.Whole, day, day) }

// Time is a time of day as a page shows it, on the language's own clock.
func (dates *Dates) Time(at time.Time) string { return dates.said(dates.table.Time, at, at) }

// Clocks are from one time of a day to another: "10:00 – 10:30 AM".
func (dates *Dates) Clocks(from, to time.Time) string {
	if sameMinute(from, to) {
		return dates.Clock(from)
	}
	return dates.said(dates.table.Clocks.of(from, to), from, to)
}

// Twelve is a time on a 12-hour clock someone chose, its half of the day where
// the screens put it for the language (web/src/lib/dateWords.ts).
func (dates *Dates) Twelve(at time.Time) string {
	said := dates.said(dates.table.Twelve, at, at)
	if dates.words.Period == "" {
		return said
	}
	period := ""
	for _, each := range dates.table.Twelve {
		if each.part == 'a' {
			period = dates.table.Names[each.list][at.Hour()]
		}
	}
	clock := fmt.Sprintf("%d:%02d", (at.Hour()+11)%12+1, at.Minute())
	if dates.words.Period == "first" {
		return period + " " + clock
	}
	return clock + " " + period
}

// Weekday is a day's name of the week, whole.
func (dates *Dates) Weekday(day time.Time) string {
	return dates.said(dates.table.Weekday, day, day)
}

// Formatted is a day in a format its reader chose for theirs, which stands the
// same in every language but for the short one's month; false for one that
// goes by the language, the whole date and the one told from today.
func (dates *Dates) Formatted(day time.Time, format string) (string, bool) {
	switch format {
	case "short":
		return dates.said(dates.table.Month, day, day) + " " + strconv.Itoa(day.Day()), true
	case "month_day_year":
		return day.Format("01/02/2006"), true
	case "day_month_year":
		return day.Format("02/01/2006"), true
	case "year_month_day":
		return day.Format("2006/01/02"), true
	}
	return "", false
}

// Apart is what stands between two dates that are written whole.
func (dates *Dates) Apart() string { return dates.table.Apart }

// Near is a day by where it is from today — today, yesterday, tomorrow, a day
// of this week by its name, of the next or the last as such, weeks from
// Monday — and "" for one further off. Both are days, of no clock.
func (dates *Dates) Near(day, today time.Time) string {
	switch days(day, today) {
	case 0:
		return dates.words.Today
	case -1:
		return dates.words.Yesterday
	case 1:
		return dates.words.Tomorrow
	}
	weekday := dates.Weekday(day)
	switch days(monday(day), monday(today)) / 7 {
	case 0:
		return weekday
	case 1:
		return strings.ReplaceAll(dates.words.Next, "{{weekday}}", weekday)
	case -1:
		return strings.ReplaceAll(dates.words.Last, "{{weekday}}", weekday)
	}
	return ""
}

func days(day, today time.Time) int {
	utc := func(at time.Time) time.Time {
		return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	}
	return int(utc(day).Sub(utc(today)).Hours() / 24)
}

func monday(day time.Time) time.Time { return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7)) }

// zonesFile is what the languages call the time zones, read once a date names its clock.
//
//go:embed zones.generated.json
var zonesFile []byte

// zoneNames has, for each zone, which of the lists is of it; for each list how
// far its zones are from UTC over a year, in minutes; and in each language what
// they are called then, "" where it has no name for them.
type zoneNames struct {
	Zones     map[string]int             `json:"zones"`
	Offsets   [][]int                    `json:"offsets"`
	Languages map[string]json.RawMessage `json:"languages"`
}

var (
	readZones = sync.OnceValue(func() zoneNames {
		all := zoneNames{}
		if err := json.Unmarshal(zonesFile, &all); err != nil {
			panic("datewords: " + err.Error())
		}
		return all
	})
	keptZones sync.Map
)

// Zone is what the language calls the clock a time is on: "Korean Standard
// Time", "Eastern Daylight Time". One it has no name for, or that is no place's,
// is said by its distance from UTC (Offset).
func (dates *Dates) Zone(at time.Time) string {
	all := readZones()
	zone, known := all.Zones[at.Location().String()]
	if !known {
		return Offset(at)
	}
	held, done := keptZones.Load(dates.language)
	if !done {
		names := [][]string{}
		if err := json.Unmarshal(all.Languages[dates.language], &names); err != nil {
			panic(fmt.Sprintf("datewords: %s: %v", dates.language, err))
		}
		held, _ = keptZones.LoadOrStore(dates.language, names)
	}
	_, seconds := at.Zone()
	if when := slices.Index(all.Offsets[zone], seconds/60); when >= 0 {
		if name := held.([][]string)[zone][when]; name != "" {
			return name
		}
	}
	return Offset(at)
}

// Offset is how far a time's clock is from UTC, as a date names a clock that
// isn't its reader's: "GMT+9", "GMT+5:30".
func Offset(at time.Time) string {
	_, seconds := at.Zone()
	if seconds == 0 {
		return "GMT"
	}
	sign := "+"
	if seconds < 0 {
		sign, seconds = "-", -seconds
	}
	said := "GMT" + sign + strconv.Itoa(seconds/3600)
	if minutes := seconds % 3600 / 60; minutes != 0 {
		said += fmt.Sprintf(":%02d", minutes)
	}
	return said
}

func sameDay(from, to time.Time) bool {
	return from.Year() == to.Year() && from.YearDay() == to.YearDay()
}

func sameMinute(from, to time.Time) bool {
	return sameDay(from, to) && from.Hour() == to.Hour() && from.Minute() == to.Minute()
}

func (between times) of(from, to time.Time) pattern {
	switch {
	case between.Half != nil && (from.Hour() < 12) != (to.Hour() < 12):
		return between.Half
	case from.Hour() != to.Hour():
		return between.Hour
	}
	return between.Minute
}

// pattern is a way of writing, in its parts.
type pattern []piece

// piece is words as they are, or a part of a date: "E" a day of the week, "L" a
// month and "a" a part of the day by the list of names each is in, "y", "M",
// "d", "h" of twelve hours, "H" of 24 and "m" in figures, two of them where
// two is set.
type piece struct {
	text  string
	part  byte
	list  int
	two   bool
	later bool
}

// UnmarshalJSON reads a pattern: "{y}년 {L0} {d}일 {a2} {h}:{mm}", with "'"
// after a part of the later date.
func (into *pattern) UnmarshalJSON(raw []byte) error {
	text := ""
	if err := json.Unmarshal(raw, &text); err != nil {
		return err
	}
	*into = pattern{}
	for text != "" {
		words, rest, more := strings.Cut(text, "{")
		if words != "" {
			*into = append(*into, piece{text: words})
		}
		if !more {
			break
		}
		name, rest, closed := strings.Cut(rest, "}")
		name, later := strings.CutSuffix(name, "'")
		if !closed || name == "" || !strings.Contains("ELayMdhHm", name[:1]) {
			return fmt.Errorf("a part {%s}", name)
		}
		each := piece{part: name[0], later: later, two: len(name) == 2 && name[1] == name[0]}
		if strings.Contains("ELa", name[:1]) {
			list, err := strconv.Atoi(name[1:])
			if err != nil {
				return err
			}
			each.list = list
		}
		*into, text = append(*into, each), rest
	}
	return nil
}

// said writes a pattern of one date, or of two.
func (dates *Dates) said(way pattern, from, to time.Time) string {
	out := strings.Builder{}
	for _, each := range way {
		at := from
		if each.later {
			at = to
		}
		number := 0
		switch each.part {
		case 0:
			out.WriteString(each.text)
			continue
		case 'E':
			out.WriteString(dates.table.Names[each.list][at.Weekday()])
			continue
		case 'L':
			out.WriteString(dates.table.Names[each.list][at.Month()-1])
			continue
		case 'a':
			out.WriteString(dates.table.Names[each.list][at.Hour()])
			continue
		case 'y':
			number = at.Year() + dates.table.Era
			if each.two {
				number %= 100
			}
		case 'M':
			number = int(at.Month())
		case 'd':
			number = at.Day()
		case 'h':
			number = (at.Hour()+11)%12 + 1
		case 'H':
			number = at.Hour()
		case 'm':
			number = at.Minute()
		}
		if each.two && number < 10 {
			out.WriteByte('0')
		}
		out.WriteString(strconv.Itoa(number))
	}
	return out.String()
}
