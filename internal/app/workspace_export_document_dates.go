package app

import (
	"strings"
	"time"
)

// A readable export writes its dates on the clock of the person exporting,
// in their account's time zone, in Markdown & CSV and HTML alike:
//
//   - a date property's CSV and Markdown give each timed end on that clock
//     and name it: "2026년 1월 2일 오전 10:30 (GMT+9)", a time set in UTC
//     "2026년 5월 6일 오후 5:00 (GMT+9)", a range "… (GMT+9) → … (GMT+9)",
//     a day alone with no name;
//   - a timed range ending on its start's day (on the clock written) says its
//     end's time alone, with no name after it, in every format
//     (dateRangeWords): "2026년 3월 5일 오후 2:00 (GMT+9)
//     → 오후 4:30", in HTML "2026년 3월 5일 오후 2:00 → 오후 4:30";
//   - its HTML gives each end on the clock the date keeps, naming that clock
//     only when its offset is not the exporter's: "2026년 1월 2일 오전 10:30",
//     "2026년 5월 6일 오전 8:00 (UTC)", "2026년 6월 7일 오전 9:15 (GMT-4)",
//     in <time datetime="2026-05-06T08:00">, marked relative when its
//     property shows it relative to today (workspaceExportTimeHTML);
//   - a row's created and edited times are on the exporter's clock without a
//     name, "2026년 11월 12일 오후 6:15", in HTML in <time datetime>, never
//     marked relative, a relative created time too;
//   - formulas work on the exporter's clock, as the app's cells do for their
//     viewer (workspaceExportDocument.queryContext).
//
// A time written without a clock of its own is on the exporter's, as the
// app shows it on its viewer's.

// exportLocation is the exporter's time zone, the server's when the document
// has none (personZoneLocation).
func (document *workspaceExportDocument) exportLocation() *time.Location {
	if document.Location == nil {
		return personZoneLocation("")
	}
	return document.Location
}

// workspaceExportTimeZone is the time zone an export writes its dates on:
// its person's clock (person_clock.go) — their account's zone, else the
// server's, named "Local" (no zone's name: its offset names it).
func workspaceExportTimeZone(zone string) (string, *time.Location) {
	if location, ok := databaseFormulaLocation(zone); ok {
		return zone, location
	}
	location := personZoneLocation("")
	return location.String(), location
}

// formulaEnvironment is a formula's environment for writing values the way
// the export reads its dates: on the exporter's clock, in its language.
func (document *workspaceExportDocument) formulaEnvironment() *databaseFormulaEnvironment {
	return &databaseFormulaEnvironment{location: document.exportLocation(), language: document.Language}
}

// dateCellPart writes a date property's value in its own date and time
// formats and the exporter's language: Text for CSV and Markdown on the
// exporter's clock, HTMLText on the date's own, and its start as DateTime.
func (document *workspaceExportDocument) dateCellPart(property *workspaceExportDocProperty, value any) workspaceExportCellPart {
	date, _ := value.(map[string]any)
	zone := mapString(date, "time_zone")
	if zone == "" {
		zone = mapString(date, "timeZone")
	}
	start, end := mapString(date, "start"), mapString(date, "end")
	ends, ok := document.dateEnds(start, end, zone)
	if !ok {
		return workspaceExportCellPart{Text: workspaceExportDateText(value)}
	}
	format, timeFormat := mapString(property.Config, "dateFormat"), mapString(property.Config, "timeFormat")
	return workspaceExportCellPart{
		Text: document.dateRangeWords(ends, format, timeFormat, true), HTMLText: document.dateRangeWords(ends, format, timeFormat, false),
		DateTime: workspaceExportClock(ends[0]), DateRelative: format == dateMentionFormatRelative,
	}
}

// dateRangeWords writes a date's ends (dateEndWords) joined by "→"; an end
// on its start's day says its time alone (dateRangeEndSaysTimeAlone), as
// the app's cell writes it.
func (document *workspaceExportDocument) dateRangeWords(ends []databaseFormulaDateEnd, format, timeFormat string, exporterClock bool) string {
	clock := func(end databaseFormulaDateEnd) time.Time {
		if end.timed && exporterClock {
			return end.at.In(document.exportLocation())
		}
		return end.at
	}
	words := make([]string, len(ends))
	for index, end := range ends {
		if index > 0 && dateRangeEndSaysTimeAlone(clock(ends[0]).Format(time.DateOnly), clock(end).Format(time.DateOnly),
			ends[0].timed && end.timed, timeFormat) {
			words[index] = dateMentionClockWords(clock(end), timeFormat, document.Language)
			continue
		}
		words[index] = document.dateEndWords(end, format, timeFormat, exporterClock)
	}
	return strings.Join(words, " → ")
}

// dateRangeEndSaysTimeAlone is the rule a range's end is written by where
// the server says a date in words: both ends with a time, shown, on one day.
func dateRangeEndSaysTimeAlone(startDay, endDay string, timed bool, timeFormat string) bool {
	return timed && timeFormat != "hidden" && startDay == endDay
}

// dateEnds reads a date's ends on the clocks they keep: a time zone's, a
// written offset's, UTC's for a time written in UTC (as a formula reads a
// date property, databaseFormulaPropertyDate), or the exporter's.
func (document *workspaceExportDocument) dateEnds(start, end, zone string) ([]databaseFormulaDateEnd, bool) {
	if _, _, ok := parseNotionMentionDateRange(start, end, zone); !ok {
		return nil, false
	}
	read, ok := databaseFormulaPropertyDate(map[string]any{"start": start, "end": end, "timeZone": zone}).(databaseFormulaDate)
	if !ok {
		return nil, false
	}
	environment := document.formulaEnvironment()
	ends := []databaseFormulaDateEnd{}
	for _, text := range strings.Split(read.Text, "/") {
		at, ok := environment.dateEnd(text, read.Zone)
		if !ok {
			return nil, false
		}
		ends = append(ends, at)
	}
	return ends, true
}

// dateEndWords writes one end: on the exporter's clock naming it, or on its
// own naming that only when its offset is not the exporter's.
func (document *workspaceExportDocument) dateEndWords(end databaseFormulaDateEnd, format, timeFormat string, exporterClock bool) string {
	if format == "" || format == dateMentionFormatRelative {
		format = "full"
	}
	if !end.timed || timeFormat == "hidden" {
		return dateMentionLabelWords(end.at.Format(time.DateOnly), format, timeFormat, document.Language, time.UTC, time.Time{})
	}
	locale := databaseFormulaLocaleFor(document.Language)
	at, zone := end.at, end.zone
	if exporterClock {
		at, zone = at.In(document.exportLocation()), document.TimeZone
	}
	words := dateMentionLabelWords(at.Format("2006-01-02T15:04"), format, timeFormat, document.Language, time.UTC, time.Time{})
	_, offset := at.Zone()
	if _, exporter := at.In(document.exportLocation()).Zone(); exporterClock || offset != exporter {
		words += " (" + databaseFormulaZoneLabel(at, zone, locale) + ")"
	}
	return words
}

// workspaceExportClock is an end as HTML's <time datetime> gives it, on its
// own clock: "2026-05-06T08:00", or a day.
func workspaceExportClock(end databaseFormulaDateEnd) string {
	if !end.timed {
		return end.at.Format(time.DateOnly)
	}
	return end.at.Format("2006-01-02T15:04")
}

// workspaceExportTimeHTML writes a date's words in HTML's <time datetime>,
// its start on its own clock. A date the app shows relative to today — a
// date mention in the relative format or in none, a date property set to
// relative — carries data-notion-date-format="relative", which Notion's HTML
// import reads back as a relative date; no other format is marked, nor any
// time format.
func workspaceExportTimeHTML(datetime string, relative bool, words string) string {
	format := ""
	if relative {
		format = ` data-notion-date-format="relative"`
	}
	return `<time datetime="` + workspaceExportEscape(datetime) + `"` + format + `>` + words + "</time>"
}

// timeHTML is a value part's words in its <time> when it is a date
// (workspaceExportTimeHTML), else the words as they are.
func (part workspaceExportCellPart) timeHTML(words string) string {
	if part.DateTime == "" {
		return words
	}
	return workspaceExportTimeHTML(part.DateTime, part.DateRelative, words)
}

// timeCellPart writes a row's created or edited time in the property's
// formats on the exporter's clock.
func (document *workspaceExportDocument) timeCellPart(property *workspaceExportDocProperty, milliseconds int64) workspaceExportCellPart {
	if milliseconds < 1 {
		return workspaceExportCellPart{}
	}
	at := time.UnixMilli(milliseconds).In(document.exportLocation())
	format, timeFormat := mapString(property.Config, "dateFormat"), mapString(property.Config, "timeFormat")
	if format == "" || format == dateMentionFormatRelative {
		format = "full"
	}
	clock := at.Format("2006-01-02T15:04")
	return workspaceExportCellPart{
		Text: dateMentionLabelWords(clock, format, timeFormat, document.Language, time.UTC, time.Time{}), DateTime: clock,
	}
}
