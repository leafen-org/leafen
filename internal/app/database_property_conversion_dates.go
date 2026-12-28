package app

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The forms a text cell made a date is read in:
//   - year first with two-digit month and day, by dashes or slashes
//     ("2027-01-05", "2027/01/05"), not "2027-1-5" nor dots;
//   - month first by slashes or dashes, a year of four digits or two
//     ("1/5/2027", "1-5-2027", "1/5/27"; "12/31/99" is 1999, fullYear), and
//     with a four-digit year day first only where month first can't be
//     ("13/01/2027" is 13 January, "05/01/2027" 1 May; "13/01/27" and
//     "21/11/02" read as none);
//   - a month's full name, its day, a comma or none, the year
//     ("January 5, 2027", "january 5, 2027", "January 5 2027");
//   - a day, a month's short name and the year, by spaces or dashes
//     ("5 Jan 2027", "5-Jan-2027"), not a full name ("5 January 2027")
//     nor "Sept";
//   - each but the last with a 24-hour time after a space ("2027-01-05
//     15:30"), a month-first day only when its month and day have two digits
//     and its year four ("13/01/2027 15:30", not "1/5/2027 15:30" nor
//     "03/04/21 15:30"); the time kept on no clock.
//
// A short month name first ("Jan 5, 2027"), a 12-hour time, dots, a Korean
// date, a weekday, a year left out and words ("tomorrow") read as no date.
// The ISO forms Leafen's own API writes ("2027-01-05T15:30", with seconds
// or an offset) are kept as written.
var (
	databasePropertyConversionYearFirst  = regexp.MustCompile(`^(\d{4})([-/])(\d{2})([-/])(\d{2})(?: (\d{1,2}):(\d{2}))?$`)
	databasePropertyConversionMonthFirst = regexp.MustCompile(`^(\d{1,2})([-/])(\d{1,2})([-/])(\d{4}|\d{2})(?: (\d{1,2}):(\d{2}))?$`)
	databasePropertyConversionMonthName  = regexp.MustCompile(
		`(?i)^(january|february|march|april|may|june|july|august|september|october|november|december) (\d{1,2}),? (\d{4})(?: (\d{1,2}):(\d{2}))?$`)
	databasePropertyConversionDayMonth = regexp.MustCompile(
		`(?i)^(\d{1,2})([ -])(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)([ -])(\d{4})$`)
)

// databasePropertyConversionDate reads one end of a text cell made a date:
// its day ("2006-01-02") or its day and time ("2006-01-02T15:04").
func databasePropertyConversionDate(value string) (string, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05", time.RFC3339, time.RFC3339Nano} {
		if _, err := time.Parse(layout, value); err == nil {
			return value, true
		}
	}
	number := func(text string) int {
		parsed, _ := strconv.Atoi(text)
		return parsed
	}
	if match := databasePropertyConversionYearFirst.FindStringSubmatch(value); match != nil && match[2] == match[4] {
		return databasePropertyConversionDateAt(number(match[1]), number(match[3]), number(match[5]), match[6], match[7])
	}
	if match := databasePropertyConversionMonthFirst.FindStringSubmatch(value); match != nil && match[2] == match[4] {
		first, second, year, short := number(match[1]), number(match[3]), fullYear(match[5]), len(match[5]) == 2
		if match[6] != "" && (short || len(match[1]) != 2 || len(match[3]) != 2) {
			return "", false
		}
		if read, ok := databasePropertyConversionDateAt(year, first, second, match[6], match[7]); ok || short {
			return read, ok
		}
		return databasePropertyConversionDateAt(year, second, first, match[6], match[7])
	}
	if match := databasePropertyConversionMonthName.FindStringSubmatch(value); match != nil {
		month, err := time.Parse("January", strings.ToUpper(match[1][:1])+strings.ToLower(match[1][1:]))
		if err != nil {
			return "", false
		}
		return databasePropertyConversionDateAt(number(match[3]), int(month.Month()), number(match[2]), match[4], match[5])
	}
	if match := databasePropertyConversionDayMonth.FindStringSubmatch(value); match != nil && match[2] == match[4] {
		month, err := time.Parse("Jan", strings.ToUpper(match[3][:1])+strings.ToLower(match[3][1:]))
		if err != nil {
			return "", false
		}
		return databasePropertyConversionDateAt(number(match[5]), int(month.Month()), number(match[1]), "", "")
	}
	return "", false
}

// databasePropertyConversionDateAt writes a day that exists, with the time
// given if any.
func databasePropertyConversionDateAt(year, month, day int, hour, minute string) (string, bool) {
	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year || int(date.Month()) != month || date.Day() != day {
		return "", false
	}
	if hour == "" {
		return date.Format(time.DateOnly), true
	}
	hours, _ := strconv.Atoi(hour)
	minutes, _ := strconv.Atoi(minute)
	if hours > 23 || minutes > 59 {
		return "", false
	}
	return fmt.Sprintf("%sT%02d:%02d", date.Format(time.DateOnly), hours, minutes), true
}

// databasePropertyConversionDateSpans is what a date cell made text keeps of
// its date: a date mention, its
// range in one, shown in full. A date mention's time without a zone or an
// offset is UTC's, so a time kept on no clock — a text cell's time read as
// written, a CSV's — takes one there: the date's own zone, else that of the
// person changing the type (zone), on whose clock their screen showed it,
// else the server's as an offset. Read as UTC's, "2027-01-05T23:30" made
// text in Seoul came back through the API and to agents at 23:30 UTC, the
// 6th in Seoul, beside the 5th on the screen (2026-12-01). A day, and a time
// with an offset or Z, stay as written.
func databasePropertyConversionDateSpans(raw, value json.RawMessage, zone func() string) []graphTextSpan {
	date := struct {
		Start    string  `json:"start"`
		End      *string `json:"end"`
		TimeZone string  `json:"timeZone"`
	}{}
	text := ""
	if json.Unmarshal(raw, &date) != nil || json.Unmarshal(value, &text) != nil || text == "" {
		return nil
	}
	span := graphTextSpan{Text: text, Mention: "date", Date: date.Start, DateFormat: "full"}
	if date.End != nil {
		span.DateEnd = *date.End
	}
	ends := []*string{&span.Date, &span.DateEnd}
	onNoClock := false
	for _, end := range ends {
		_, wall := databaseQueryWallTime(*end, time.UTC)
		onNoClock = onNoClock || wall
	}
	if !onNoClock {
		return []graphTextSpan{span}
	}
	clock, named := time.Local, ""
	for _, name := range []string{date.TimeZone, databasePropertyConversionZone(zone)} {
		if location, err := time.LoadLocation(name); name != "" && name != "Local" && err == nil {
			clock, named = location, name
			break
		}
	}
	for _, end := range ends {
		if at, wall := databaseQueryWallTime(*end, clock); wall && named != "" {
			// A time in a zone, as Leafen's editor writes one: to the minute.
			*end = at.Format("2006-01-02T15:04")
		} else if wall {
			*end = at.Format(time.RFC3339)
		}
	}
	span.DateTimeZone = named
	return []graphTextSpan{span}
}

func databasePropertyConversionZone(zone func() string) string {
	if zone == nil {
		return ""
	}
	return zone()
}
