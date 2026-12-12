package app

import (
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// workspaceExportDateMention is a date mention as an export writes it. The
// editor shows a mention relative to today ("@오늘", "@어제") and keeps the
// words of the day it was written, which are wrong a day later. An export,
// Markdown & CSV and HTML alike, writes the date in the language of the
// person exporting and in the mention's own date and time formats, a
// relative one as the full date: "2026년 11월 7일 오후 3:31", "11/20/2026",
// "15:31", a range "2026년 11월 6일 → 2026년 11월 8일". A time is on the clock
// it keeps (its time zone, the offset or "Z" it was written with), naming
// that clock when its offset is not the exporter's, "2026년 11월 20일 오전
// 10:00 (GMT-5)", "… 오후 8:00 (UTC)" (Tokyo's none for a Seoul exporter),
// and an end on its start's day says its time alone, "… (GMT-5) → 오전
// 11:00", as the app's copy gives it (dateMentionCopyText). Its Markdown
// writes the words alone; its HTML writes "@" and them in <time datetime="…">,
// marked when the mention is relative (relative).
type workspaceExportDateMention struct {
	Start, End, TimeZone, Format, TimeFormat string
}

func workspaceExportDateMentionFromAttributes(attributes map[string]any) workspaceExportDateMention {
	return workspaceExportDateMention{
		Start: mapString(attributes, "date"), End: mapString(attributes, "dateEnd"),
		TimeZone: mapString(attributes, "dateTimeZone"), Format: mapString(attributes, "dateFormat"),
		TimeFormat: mapString(attributes, "dateTimeFormat"),
	}
}

// relative is whether the app shows the mention relative to today: in the
// relative format, or in none it knows, as a mention reads without one
// (date_mention_format.go); its HTML says so (workspaceExportTimeHTML).
func (mention workspaceExportDateMention) relative() bool {
	return mention.Format == dateMentionFormatRelative || !validDateMentionFormat(mention.Format)
}

// words are the mention's date in language, its clock named when it is not
// the exporter's, and its start as a datetime; ok is false for a mention without
// a date it can read, which keeps its words.
func (mention workspaceExportDateMention) words(language string, exporter *time.Location) (words, datetime string, ok bool) {
	from, to, ok := parseNotionMentionDateRange(mention.Start, mention.End, mention.TimeZone)
	if !ok {
		return "", "", false
	}
	format := mention.Format
	if format == "" || format == dateMentionFormatRelative {
		format = "full"
	}
	clock := func(moment notionMentionMoment) string {
		if !moment.timed {
			return moment.day
		}
		return moment.at.Format("2006-01-02T15:04")
	}
	// A time keeps a clock of its own by its zone or by the offset or "Z" it
	// was written with; one on neither is on the exporter's and names none.
	_, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(mention.Start))
	ownClock := mention.TimeZone != "" || err == nil
	named := from.timed && ownClock && exporter != nil &&
		zoneOffsetAt(from.at, from.at.Location()) != zoneOffsetAt(from.at, exporter)
	locale := databaseFormulaLocaleFor(language)
	name := func(moment notionMentionMoment) string {
		if !named || !moment.timed {
			return ""
		}
		return " (" + databaseFormulaZoneLabel(moment.at, mention.TimeZone, locale) + ")"
	}
	words = dateMentionLabelWords(clock(from), format, mention.TimeFormat, language, time.UTC, time.Time{}) + name(from)
	if to != nil {
		if dateRangeEndSaysTimeAlone(clock(from)[:len(time.DateOnly)], clock(*to)[:len(time.DateOnly)], from.timed && to.timed, mention.TimeFormat) {
			words += " → " + dateMentionClockWords(to.at, mention.TimeFormat, language)
		} else {
			words += " → " + dateMentionLabelWords(clock(*to), format, mention.TimeFormat, language, time.UTC, time.Time{}) + name(*to)
		}
	}
	return words, clock(from), true
}

// workspaceExportLanguage is the language an export writes its dates in: the
// one its person asked in, or else their account's.
func workspaceExportLanguage(app core.App, job storedJob, payload workspaceExportJobPayload) string {
	if payload.Language != "" {
		return payload.Language
	}
	// dropped read: words' language only; unread, the default is used
	if language, err := serverTextLanguage(app, job.Owner, nil); err == nil {
		return language
	}
	return accountLanguageKo
}

// workspaceExportServerOrigin is the address a link out of an export takes:
// the one this server knows is its own, as a mail's link (mailServerOrigin),
// with no request to go by.
func workspaceExportServerOrigin(app core.App) string {
	return mailServerOrigin(app, &http.Request{})
}
