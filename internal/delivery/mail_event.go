package delivery

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// An event that goes with a mail, for its reader's calendar: a file Leafen
// writes from what it is given (RFC 5545), so nothing else is in it. With
// someone who organizes it, it is an invitation (RFC 5546, RFC 6047): the
// reader's calendar asks them to accept or decline, and tells the organizer by
// mail of its own. Without, it is a date they may add.

// MailEvent is an event for a calendar.
type MailEvent struct {
	// UID names it: the same one sent again changes the event the calendar has.
	UID   string
	Title string
	Place string
	// Text is what else its reader is to know of it, on as many lines as it has.
	Text string
	// Start and End are a day (2026-12-24), of which End is the first it
	// doesn't take, or a time (2026-12-24T10:00:00+09:00), both of a kind.
	// With no End it takes its Start's day, or an hour.
	Start, End string
	// Cancelled takes it off the calendar.
	Cancelled bool
	// Asked is when it was asked for: a calendar goes by the latest asked for,
	// whichever mail came last.
	Asked time.Time
	// Organizer is the person who invites its reader, as they read and answer
	// them. With no address there is none, and it is a date from Name at the
	// address the mail itself comes from.
	Organizer Sender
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

// Invites says whether the event, in a mail to an address, asks its reader to
// accept: someone organizes it, and it isn't the reader themself.
func (event MailEvent) Invites(to string) bool {
	return event.Organizer.Address != "" && !strings.EqualFold(event.Organizer.Address, to)
}

// parts are what a mail from a server's address to a reader's carries the
// event as: a file, and for an invitation the same beside the mail's words,
// where a mail program that keeps a calendar looks for one. The file says no
// method then, so it isn't taken for a second invitation.
func (event MailEvent) parts(from Sender, to string) (beside *MailFile, file MailFile, err error) {
	start, end, err := event.times()
	if err != nil {
		return nil, MailFile{}, err
	}
	invites := event.Invites(to)
	method, status := "PUBLISH", "CONFIRMED"
	switch {
	case event.Cancelled:
		method, status = "CANCEL", "CANCELLED"
	case invites:
		method = "REQUEST"
	}
	lines := []string{
		"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Leafen//Leafen//EN", "METHOD:" + method, "BEGIN:VEVENT",
		"UID:" + calendarText(event.UID),
		"DTSTAMP:" + event.Asked.UTC().Format("20060102T150405Z"),
		"SEQUENCE:" + strconv.FormatInt(event.revision(), 10),
		"DTSTART" + start, "DTEND" + end,
		"SUMMARY:" + calendarText(event.Title),
	}
	if event.Place != "" {
		lines = append(lines, "LOCATION:"+calendarText(event.Place))
	}
	if text := calendarLines(event.Text); text != "" {
		lines = append(lines, "DESCRIPTION:"+text)
	}
	lines = append(lines, event.people(from, to)...)
	lines = append(lines, "STATUS:"+status, "END:VEVENT", "END:VCALENDAR")
	var out strings.Builder
	for _, line := range lines {
		out.WriteString(foldedCalendarLine(line))
	}
	file = MailFile{Name: "event.ics", Type: "text/calendar; charset=UTF-8; method=" + method, Data: []byte(out.String())}
	if invites {
		beside = &MailFile{Type: file.Type, Data: file.Data}
		file.Type = "text/calendar; charset=UTF-8"
	}
	return beside, file, nil
}

// people are the event's organizer and, in an invitation, its one attendee,
// the reader: no one else's address is in it.
func (event MailEvent) people(from Sender, to string) []string {
	by, behalf := event.Organizer, ""
	if by.Address == "" {
		by.Address = from.Address
	} else if from.Address != "" && !strings.EqualFold(from.Address, by.Address) {
		// Sent for them by the server: answers still go to the organizer.
		behalf = `;SENT-BY="` + calendarAddress(from.Address) + `"`
	}
	if by.Address == "" {
		return nil
	}
	named := ""
	if name := calendarQuoted(by.Name); name != "" {
		named = `;CN="` + name + `"`
	}
	lines := []string{"ORGANIZER" + named + behalf + ":" + calendarAddress(by.Address)}
	switch {
	case !event.Invites(to):
	case event.Cancelled:
		lines = append(lines, "ATTENDEE:"+calendarAddress(to))
	default:
		lines = append(lines, "ATTENDEE;CUTYPE=INDIVIDUAL;ROLE=REQ-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:"+calendarAddress(to))
	}
	return lines
}

// File is the event as its reader takes it themself, from a page and not from a
// mail: the file a mail would carry for one nobody organizes. No mail brought
// it, so whoever invites them isn't asked for an answer in it.
func (event MailEvent) File() (string, error) {
	event.Organizer = Sender{}
	_, file, err := event.parts(Sender{}, "")
	return string(file.Data), err
}

// calendarQuoted is a name as a calendar's quoted value has it: no mark ends
// it, and it is on one line.
func calendarQuoted(name string) string {
	return strings.TrimSpace(strings.Map(func(letter rune) rune {
		switch {
		case letter == '"':
			return '\''
		case unicode.IsControl(letter):
			return ' '
		}
		return letter
	}, strings.ToValidUTF8(name, "")))
}

// calendarAddress is a mail address as a calendar names a person (RFC 6068):
// what would mean something else there is written by its number.
func calendarAddress(address string) string {
	escaped := func(part string) string {
		return strings.NewReplacer("&", "%26", "=", "%3D", "@", "%40", ":", "%3A").Replace(url.PathEscape(part))
	}
	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return "mailto:" + escaped(address)
	}
	return "mailto:" + escaped(address[:at]) + "@" + escaped(address[at+1:])
}

// revision is the event's number, by which a later one takes the place of the
// one before: two a second, so what is cancelled in the second it was made is
// cancelled (RFC 5546 2.1.4).
func (event MailEvent) revision() int64 {
	number := 2 * max(event.Asked.Unix()-calendarSequenceFrom, 0)
	if event.Cancelled {
		number++
	}
	return number
}

// calendarSequenceFrom is what an event's numbers count from: 2026 began.
const calendarSequenceFrom = 1767225600

// calendarLines is a text of several lines as a calendar's value, which has
// them on one: where one ends is written, so none begins a line of the file.
func calendarLines(text string) string {
	lines := strings.Split(strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u0085", "\n", "\u2028", "\n", "\u2029", "\n").Replace(text)), "\n")
	for index, line := range lines {
		lines[index] = calendarText(line)
	}
	return strings.Join(lines, `\n`)
}

// calendarText is a text as a calendar's value: its marks escaped, on one line.
func calendarText(text string) string {
	text = strings.Map(func(letter rune) rune {
		// What parts lines in Unicode does so for some who read the file.
		if unicode.IsControl(letter) || letter == '\u2028' || letter == '\u2029' {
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
