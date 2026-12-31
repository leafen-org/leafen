package app

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A date cell a CSV import or merge reads keeps its value: an import never
// drops what the person brought. Besides the forms Notion's import infers a
// date from (workspaceImportCSVDateTime) and the days a column chosen as a
// date takes (workspaceImportCSVISODay, parseWorkspaceImportCSVDate), it reads a date as Leafen's and
// Notion's Markdown & CSV exports write one (workspace_export_document_dates.go),
// so an exported table edited and merged back keeps its dates: a day in
// words or numbers — "December 31, 2026", "Dec 31, 2026", "2026년 12월 31일",
// "12/31/2026", "2026/12/31" — a 12- or 24-hour time after it — "11:30 PM",
// "오후 11:30", "23:30" — the clock it is on named in brackets after it —
// "(GMT+9)", "(GMT-4:30)", "(UTC)", "(EST)" — and a range's two ends joined
// by "→", an end on its start's day by its time alone as both write it
// ("… (GMT+9) → 오후 4:30"). A time whose clock is named is that moment on that fixed clock; one
// without is kept as written until it is put on the importer's clock, by
// their time zone's name (workspaceImportCSVDate).
// What none of these reads is left out of the cell and counted
// (workspaceImportCSVUnread), so the import says so.

var (
	workspaceImportCSVClockNamePattern  = regexp.MustCompile(`^(.*\S)\s*\(([^()]+)\)$`)
	workspaceImportCSVOffsetNamePattern = regexp.MustCompile(`^(?:GMT|UTC)\s*([+-])(\d{1,2})(?::?(\d{2}))?$`)
	workspaceImportCSVTwelveHourPattern = regexp.MustCompile(`(?i)^(.*\S)\s+(\d{1,2}):(\d{2})\s*([ap])\.?\s?m\.?$`)
	workspaceImportCSVMeridiemPattern   = regexp.MustCompile(`^(.*\S)\s+(오전|오후)\s*(\d{1,2}):(\d{2})$`)
	workspaceImportCSVDayClockPattern   = regexp.MustCompile(`^(.*\S)\s+(\d{1,2}):(\d{2})$`)
	workspaceImportCSVTimeAlonePattern  = regexp.MustCompile(`(?i)^(?:(?:오전|오후)\s*)?\d{1,2}:\d{2}(?:\s*[ap]\.?\s?m\.?)?(?:\s*\([^()]+\))?$`)
	workspaceImportCSVDayMonthPattern   = regexp.MustCompile(`^(\d{1,2})([/.-])(\d{1,2})([/.-])(\d{4}|\d{2})(\s.*)?$`)
)

var (
	workspaceImportCSVZoneNamesOnce sync.Once
	workspaceImportCSVZoneNames     map[string]int
)

// workspaceImportCSVZoneNameOffset is the offset, in seconds east of UTC, a
// clock an export names stands for: an offset ("GMT+9", "GMT-4:30"), UTC or
// GMT, or a zone's short name in English or Korean ("EST", "PDT"), each of
// which names one offset.
func workspaceImportCSVZoneNameOffset(name string) (int, bool) {
	name = strings.TrimSpace(name)
	switch strings.ToUpper(name) {
	case "UTC", "GMT", "Z":
		return 0, true
	}
	if match := workspaceImportCSVOffsetNamePattern.FindStringSubmatch(strings.ToUpper(name)); match != nil {
		hours, _ := strconv.Atoi(match[2])
		minutes, _ := strconv.Atoi(match[3])
		if hours > 14 || minutes > 59 {
			return 0, false
		}
		offset := hours*3600 + minutes*60
		if match[1] == "-" {
			offset = -offset
		}
		return offset, true
	}
	workspaceImportCSVZoneNamesOnce.Do(func() {
		workspaceImportCSVZoneNames = map[string]int{}
		for _, table := range []map[string]map[int]string{englishTimeZoneShortNames, koreanTimeZoneShortNames} {
			for _, names := range table {
				for minutes, short := range names {
					workspaceImportCSVZoneNames[short] = minutes * 60
				}
			}
		}
	})
	offset, ok := workspaceImportCSVZoneNames[name]
	return offset, ok
}

// workspaceImportCSVOffsetText writes an offset as an RFC 3339 time ends:
// "Z" for UTC, else "+09:00".
func workspaceImportCSVOffsetText(offset int) string {
	if offset == 0 {
		return "Z"
	}
	sign := "+"
	if offset < 0 {
		sign, offset = "-", -offset
	}
	return fmt.Sprintf("%s%02d:%02d", sign, offset/3600, offset%3600/60)
}

// workspaceImportCSVDate reads a date cell: its start, its end when it is a
// range, and the time zone its times are kept on. A range's day without a
// time beside a time is that day's midnight on the same clock. A time that
// names no clock is the importer's moment ("2026-11-30T09:05" in Seoul is
// 09:05+09:00), so every reader reads the same one, and is kept on their time
// zone by its name, as the screen keeps a time a person sets
// (the web's writerClock.ts): Notion's merge and its new database from a CSV
// keep such a time on the importer's zone by name (seen 2026-11-29: its record
// holds time_zone "Asia/Seoul" for "2026-11-30 09:05" read in Seoul). Kept so,
// the time moved onto a day across a summer-time switch takes that day's
// offset; kept on the offset alone, a New York time moved from November to
// July stayed at -05:00, an hour off. A cell whose times name their own clock
// keeps that fixed clock and no zone, and so does one with no named zone to
// keep (the server's clock, personLocation); with no clock a time is kept as
// written.
func workspaceImportCSVDate(value string, clock *time.Location, order workspaceImportCSVDayOrder) (string, string, string, bool) {
	start, end, ok := workspaceImportCSVDateEnds(value, order)
	if !ok || clock == nil {
		return start, end, "", ok
	}
	zone := ""
	floating := func(text string) bool { return len(text) == len("2006-01-02T15:04") }
	named := func(text string) bool { return len(text) > len("2006-01-02T15:04") }
	if (floating(start) || floating(end)) && !named(start) && !named(end) {
		zone = workspaceImportCSVZoneName(clock)
	}
	return workspaceImportCSVOnClock(start, clock), workspaceImportCSVOnClock(end, clock), zone, true
}

// workspaceImportCSVZoneName is the name a date keeps the importer's clock
// by: their time zone's, none for the server's, which has none to keep.
func workspaceImportCSVZoneName(clock *time.Location) string {
	if clock == time.Local || clock.String() == "Local" {
		return ""
	}
	return clock.String()
}

// workspaceImportCSVOnClock puts a time written without a clock on one.
func workspaceImportCSVOnClock(text string, clock *time.Location) string {
	wall, err := time.ParseInLocation("2006-01-02T15:04", text, clock)
	if err != nil {
		return text
	}
	return wall.Format(time.RFC3339)
}

func workspaceImportCSVDateEnds(value string, order workspaceImportCSVDayOrder) (string, string, bool) {
	parts := strings.Split(strings.TrimSpace(value), "→")
	if len(parts) > 2 {
		return "", "", false
	}
	for index := range parts {
		parts[index] = workspaceImportCSVInOrder(parts[index], order)
	}
	start, ok := workspaceImportCSVDateEnd(parts[0])
	if !ok {
		return "", "", false
	}
	if len(parts) == 1 {
		return start, "", true
	}
	end, ok := workspaceImportCSVDateEnd(parts[1])
	if !ok {
		end, ok = workspaceImportCSVEndTime(parts[1], start)
	}
	if !ok {
		return "", "", false
	}
	timed := func(text string) bool { return len(text) > len("2006-01-02") }
	if timed(start) != timed(end) {
		midnight := func(day, other string) string { return day + "T00:00" + other[len("2006-01-02T15:04"):] }
		if timed(start) {
			end = midnight(end, start)
		} else {
			start = midnight(start, end)
		}
	}
	return start, end, true
}

// workspaceImportCSVEndTime reads a range's end written as its time alone:
// on its start's day, on the clock it names or else the start's.
func workspaceImportCSVEndTime(value, start string) (string, bool) {
	raw := strings.TrimSpace(value)
	clock := len("2006-01-02T15:04")
	if len(start) < clock || !workspaceImportCSVTimeAlonePattern.MatchString(raw) {
		return "", false
	}
	end, ok := workspaceImportCSVDateEnd(start[:len(time.DateOnly)] + " " + raw)
	if !ok || len(end) > clock {
		return end, ok
	}
	return end + start[clock:], true
}

// workspaceImportCSVInOrder writes a day of two numbers and a year
// ("05/03/2026", "05.03.26") as the day its column's order reads
// (workspace_import_csv_day_order.go: the one its cells settle, a property
// shown "일/월/년", a screen that writes days so), so the readers below keep
// it: "2026-03-05" in a column read day first. One no order makes a day of is
// left.
func workspaceImportCSVInOrder(text string, order workspaceImportCSVDayOrder) string {
	day, ok := workspaceImportCSVNumbersOfDay(text)
	if !ok || day.in(order) == "" {
		return text
	}
	return day.in(order) + day.rest
}

// workspaceImportCSVDateEnd reads one end of a date: its day, or its day and
// time ("2006-01-02T15:04"), with the offset of the clock it names.
func workspaceImportCSVDateEnd(value string) (string, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return "", false
	}
	if read, ok := workspaceImportCSVDateTime(raw); ok {
		return read, true
	}
	if read, ok := workspaceImportCSVISODay(raw); ok {
		return read, true
	}
	words, offset, named := raw, 0, false
	if match := workspaceImportCSVClockNamePattern.FindStringSubmatch(raw); match != nil {
		var ok bool
		if offset, ok = workspaceImportCSVZoneNameOffset(match[2]); !ok {
			return "", false
		}
		words, named = match[1], true
	}
	hour, minute, timed := 0, 0, false
	if match := workspaceImportCSVTwelveHourPattern.FindStringSubmatch(words); match != nil {
		hour, minute = workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3])
		if hour < 1 || hour > 12 {
			return "", false
		}
		hour %= 12
		if strings.EqualFold(match[4], "p") {
			hour += 12
		}
		words, timed = match[1], true
	} else if match := workspaceImportCSVMeridiemPattern.FindStringSubmatch(words); match != nil {
		hour, minute = workspaceImportCSVInt(match[3]), workspaceImportCSVInt(match[4])
		if hour > 12 {
			return "", false
		}
		hour %= 12
		if match[2] == "오후" {
			hour += 12
		}
		words, timed = match[1], true
	} else if match := workspaceImportCSVDayClockPattern.FindStringSubmatch(words); match != nil {
		hour, minute = workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3])
		words, timed = match[1], true
	}
	if !timed && named || hour > 23 || minute > 59 {
		return "", false
	}
	day, ok := parseWorkspaceImportCSVDate(words)
	if !ok {
		return "", false
	}
	if !timed {
		return day, true
	}
	clock := fmt.Sprintf("%sT%02d:%02d", day, hour, minute)
	if !named {
		return clock, true
	}
	return clock + ":00" + workspaceImportCSVOffsetText(offset), true
}

// workspaceImportCSVUnread is what an import's cells hold that their
// properties couldn't take, by column: how many cells were left empty, and
// the numbers of the first rows they are in.
type workspaceImportCSVUnread struct {
	columns []workspaceImportUnreadColumn
}

// workspaceImportCSVUnreadLines is how many rows a column names at most.
const workspaceImportCSVUnreadLines = 10

func (unread *workspaceImportCSVUnread) add(column string, line int) {
	if unread == nil {
		return
	}
	for index := range unread.columns {
		if unread.columns[index].Column == column {
			unread.columns[index].Cells++
			if len(unread.columns[index].Lines) < workspaceImportCSVUnreadLines {
				unread.columns[index].Lines = append(unread.columns[index].Lines, line)
			}
			return
		}
	}
	unread.columns = append(unread.columns, workspaceImportUnreadColumn{Column: column, Cells: 1, Lines: []int{line}})
}

// list is the columns with a cell left empty, in the order the import met them.
func (unread *workspaceImportCSVUnread) list() []workspaceImportUnreadColumn {
	if unread == nil {
		return nil
	}
	return unread.columns
}

// workspaceImportUnreadWarning says, in an import's answer, which cells it
// left empty because their property couldn't take what they said.
func workspaceImportUnreadWarning(columns []workspaceImportUnreadColumn) string {
	if len(columns) == 0 {
		return ""
	}
	cells, named := 0, make([]string, 0, len(columns))
	for _, column := range columns {
		cells += column.Cells
		lines := make([]string, len(column.Lines))
		for index, line := range column.Lines {
			lines[index] = strconv.Itoa(line)
		}
		more := ""
		if column.Cells > len(column.Lines) {
			more = ", …"
		}
		word := "row"
		if column.Cells > 1 {
			word = "rows"
		}
		named = append(named, fmt.Sprintf("%q (%s %s%s)", column.Column, word, strings.Join(lines, ", "), more))
	}
	return fmt.Sprintf("%d cell(s) were left empty because their property couldn't read what they said: %s.", cells, strings.Join(named, "; "))
}

// workspaceImportCSVReading is how an import reads a CSV's cells: each row's
// number in the file (readWorkspaceImportCSVRows), where what it couldn't read is counted, the
// importer's clock (personLocation), whether their screen writes a day day
// first, and the date columns whose order the cells left unsettled
// (workspace_import_csv_day_order.go).
type workspaceImportCSVReading struct {
	unread         *workspaceImportCSVUnread
	numbers        []int
	clock          *time.Location
	screenDayFirst bool
	// marks is how the importer writes numbers (workspace_import_csv_numbers.go).
	marks     numberMarks
	dayOrders *[]workspaceImportCSVDayOrderNote
	// pageAt finds the page of its batch a document's link names
	// (workspace_import_batch_links.go).
	pageAt func(href string) string
}

// numberMarks is how a number column of these cells reads.
func (reading *workspaceImportCSVReading) numberMarks(cells []string) numberMarks {
	if reading == nil {
		return workspaceImportCSVNumberMarks(cells, numberMarks{})
	}
	return workspaceImportCSVNumberMarks(cells, reading.marks)
}

// importerClock is the clock a time without one is read on; none keeps it as written.
func (reading *workspaceImportCSVReading) importerClock() *time.Location {
	if reading == nil {
		return nil
	}
	return reading.clock
}

// of is the reading of rows of these numbers.
func (reading *workspaceImportCSVReading) of(numbers []int) *workspaceImportCSVReading {
	if reading == nil {
		return nil
	}
	copied := *reading
	copied.numbers = numbers
	return &copied
}

// missed counts a cell of a row, by its index, its property couldn't read.
func (reading *workspaceImportCSVReading) missed(column string, row int) {
	if reading != nil {
		reading.unread.add(column, reading.numbers[row])
	}
}
