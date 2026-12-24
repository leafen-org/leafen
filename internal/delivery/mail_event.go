package delivery

import (
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// An event that goes with a mail, for its reader's calendar: a file Leafen
// writes from what it is given (RFC 5545), so nothing else is in it.

// MailEvent is an event for a calendar.
type MailEvent struct {
	// UID names it: the same one sent again changes the event the calendar has.
	UID   string
	Title string
	Place string
	// Start and End are a day (2026-12-24), of which End is the first it
	// doesn't take, or a time (2026-12-24T10:00:00+09:00), both of a kind.
	// With no End it takes its Start's day, or an hour.
	Start, End string
	// Cancelled takes it off the calendar.
	Cancelled bool
}

var errMailEventTimes = errors.New("an event's start and end are both days (2026-12-24) or both times with their zone (2026-12-24T10:00:00+09:00), the end after the start")

// times are the event's start and end as a calendar reads them.
func (event MailEvent) times() (start, end string, err error) {
	read := func(text string) (time.Time, bool, error) {
		if day, err := time.Parse(time.DateOnly, text); err == nil {
			return day, true, nil
		}
		at, err := time.Parse(time.RFC3339, text)
		return at, false, err
	}
	from, whole, err := read(event.Start)
	if err != nil {
		return "", "", errMailEventTimes
	}
	till := from.Add(time.Hour)
	if whole {
		till = from.AddDate(0, 0, 1)
	}
	if event.End != "" {
		until, days, err := read(event.End)
		if err != nil || days != whole || !until.After(from) {
			return "", "", errMailEventTimes
		}
		till = until
	}
	if from.Year() < 1970 || till.Year() > 9999 {
		return "", "", errMailEventTimes
	}
	if whole {
		return ";VALUE=DATE:" + from.Format("20060102"), ";VALUE=DATE:" + till.Format("20060102"), nil
	}
	const utc = "20060102T150405Z"
	return ":" + from.UTC().Format(utc), ":" + till.UTC().Format(utc), nil
}

// Check says why an event can't be written, nil where it can.
func (event MailEvent) Check() error {
	_, _, err := event.times()
	return err
}

// File is the event as a file that goes with a mail, as things stand at now.
func (event MailEvent) File(now time.Time) (MailFile, error) {
	start, end, err := event.times()
	if err != nil {
		return MailFile{}, err
	}
	method, status := "PUBLISH", "CONFIRMED"
	if event.Cancelled {
		method, status = "CANCEL", "CANCELLED"
	}
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Leafen//Leafen//EN", "METHOD:" + method, "BEGIN:VEVENT",
		"UID:" + calendarText(event.UID),
		"DTSTAMP:" + now.UTC().Format("20060102T150405Z"),
		// A later one takes the place of the one before.
		"SEQUENCE:" + strconv.FormatInt(max(now.Unix()-calendarSequenceFrom, 0), 10),
		"DTSTART" + start, "DTEND" + end,
		"SUMMARY:" + calendarText(event.Title),
	}
	if event.Place != "" {
		lines = append(lines, "LOCATION:"+calendarText(event.Place))
	}
	lines = append(lines, "STATUS:"+status, "END:VEVENT", "END:VCALENDAR")
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(foldedCalendarLine(line))
	}
	return MailFile{Name: "event.ics", Type: "text/calendar; charset=UTF-8; method=" + method, Data: []byte(out.String())}, nil
}

// calendarSequenceFrom is what an event's numbers count from: 2026 began.
const calendarSequenceFrom = 1767225600

// calendarText is a text as a calendar's value: its marks escaped, on one line.
func calendarText(text string) string {
	text = strings.Map(func(letter rune) rune {
		if unicode.IsControl(letter) {
			return ' '
		}
		return letter
	}, text)
	return strings.NewReplacer(`\`, `\\`, `;`, `\;`, `,`, `\,`).Replace(text)
}

// foldedCalendarLine is a line as a calendar's file has it, 75 bytes at most
// and going on after a space.
func foldedCalendarLine(line string) string {
	var out strings.Builder
	room := 75
	for _, letter := range line {
		size := utf8.RuneLen(letter)
		if size < 0 {
			letter, size = utf8.RuneError, 3
		}
		if size > room {
			out.WriteString("\r\n ")
			room = 74
		}
		out.WriteRune(letter)
		room -= size
	}
	return out.String() + "\r\n"
}
