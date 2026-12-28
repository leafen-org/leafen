package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	workspaceImportCSVNumberPattern     = regexp.MustCompile(`^[-+]?(?:\d+|\d*\.\d+)$`)
	workspaceImportCSVPercentPattern    = regexp.MustCompile(`^(?:\d+|\d*\.\d+)%$`)
	workspaceImportCSVDigitsPattern     = regexp.MustCompile(`^\d+$`)
	workspaceImportCSVCurrencyPattern   = regexp.MustCompile(`^([+-]?)(?:[A-Z]{0,3}\p{Sc}|[A-Z]{3}[ \x{00a0}])\s*([+-]?)(\d.*)$`)
	workspaceImportCSVKoreanDatePattern = regexp.MustCompile(`^(\d{4})\s*년\s*(\d{1,2})\s*월\s*(\d{1,2})\s*일?$`)
	workspaceImportCSVYMDPattern        = regexp.MustCompile(`^(\d{4})\s*[-/.]\s*(\d{1,2})\s*[-/.]\s*(\d{1,2})\.?$`)
	workspaceImportCSVUSDatePattern     = regexp.MustCompile(`^(\d{1,2})\s*[-/.]\s*(\d{1,2})\s*[-/.]\s*(\d{2,4})$`)
	workspaceImportCSVEmailPattern      = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
	workspaceImportCSVSchemeURLPattern  = regexp.MustCompile(`(?i)^[a-z][a-z\d+.-]*://\S+$`)
	workspaceImportCSVBareURLPattern    = regexp.MustCompile(`(?i)^(?:[a-z\d](?:[a-z\d-]*[a-z\d])?\.)+[a-z]{2,}(?::\d+)?(?:[/?#]\S*)?$`)
	workspaceImportCSVURLSchemePattern  = regexp.MustCompile(`(?i)^[a-z][a-z\d+.-]*:(?:\D|$)`)
	// The days, and times, Notion's import reads a date column from (seen
	// 2026-11-12); web/src/lib/csvImportModel.ts reads the same.
	workspaceImportCSVDashDateTimePattern  = regexp.MustCompile(`(?i)^(\d{4})-(\d{1,2})-(\d{1,2})(?:[ T](\d{1,2}):(\d{2})(?::(\d{2})(?:\.\d+)?)?(Z|[+-]\d{2}:?\d{2})?)?$`)
	workspaceImportCSVSlashYearDateTime    = regexp.MustCompile(`^(\d{4})/(\d{1,2})/(\d{1,2})(?: (\d{1,2}):(\d{2})(?::(\d{2}))?)?$`)
	workspaceImportCSVSlashDateTimePattern = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})(?: (\d{1,2}):(\d{2})(?::(\d{2}))?)?$`)
	workspaceImportCSVShortYearPattern     = regexp.MustCompile(`^\d{1,2}/\d{1,2}/\d{2}$`)
	workspaceImportCSVYearMonthPattern     = regexp.MustCompile(`^(\d{4})-(\d{2})$`)
	workspaceImportCSVISODayPattern        = regexp.MustCompile(`^([12]\d{3})(?:(\d{2})(\d{2})|-W(\d{2}))?$`)
	workspaceImportCSVFullMonthPattern     = regexp.MustCompile(`(?i)^(january|february|march|april|may|june|july|august|september|october|november|december) (\d{1,2}),? (\d{4})$`)
	workspaceImportCSVMonthDayPattern      = regexp.MustCompile(`(?i)^([a-z]{3,9})\.? (\d{1,2}), (\d{4})$`)
	workspaceImportCSVDayShortMonthPattern = regexp.MustCompile(`(?i)^(\d{1,2})([ -])(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)([ -])(\d{4})$`)
)

// inferWorkspaceImportCSVType is the type, and for a number its format, a
// column of a CSV in a ZIP takes from its filled values, as Notion's ZIP import
// infers it (seen 2026-11-12): a number when every value is one — signed, or
// a percent without a sign, with no thousands commas — a column of percents
// shown as percents, and a column of amounts in one currency shown in it
// (seen 2026-12-01, workspace_import_csv_amounts.go); then a checkbox, an
// email, a URL (with a scheme or a bare domain, workspaceImportCSVBareURL) or a date
// (workspaceImportCSVDateAlone) when every value reads as one; else text, which
// its callers read again as a select when it holds a few names over and over
// (workspaceImportCSVOptionsType). An export's files property comes before these
// (workspace_import_csv_files.go). The CSV window infers its columns itself,
// with a looser rule (csvImportModel.ts), and sends the types it chose. A
// Markdown file's table holding a picture is typed so too
// (workspace_import_markdown_picture_tables.go).
func inferWorkspaceImportCSVType(values []string) (string, string) {
	if len(values) == 0 {
		return graphValueTypeRichText, ""
	}
	every := func(reads func(string) bool) bool {
		for _, value := range values {
			if !reads(value) {
				return false
			}
		}
		return true
	}
	switch {
	case workspaceImportCSVFilesColumn(values):
		return graphValueTypeFiles, ""
	case every(workspaceImportCSVPercentPattern.MatchString):
		return graphValueTypeNumber, "percent"
	case every(func(value string) bool {
		return workspaceImportCSVNumberPattern.MatchString(value) || workspaceImportCSVPercentPattern.MatchString(value)
	}):
		return graphValueTypeNumber, ""
	case workspaceImportCSVAmountsFormat(values) != "":
		return graphValueTypeNumber, workspaceImportCSVAmountsFormat(values)
	case every(func(value string) bool { return workspaceImportCSVCheckboxWords[value] }):
		return graphValueTypeCheckbox, ""
	case every(workspaceImportCSVEmailPattern.MatchString):
		return graphValueTypeEmail, ""
	case every(func(value string) bool {
		return workspaceImportCSVSchemeURLPattern.MatchString(value) || workspaceImportCSVBareURL(value)
	}):
		return graphValueTypeURL, ""
	case every(workspaceImportCSVDateAlone):
		return graphValueTypeDate, ""
	}
	return graphValueTypeRichText, ""
}

// workspaceImportCSVDateAlone is whether a cell makes its column one of dates by
// itself: a year and month ("2019-02") only from 1900 to 2099, as "1203-04" is
// a room or an item, whose words a date would lose (the window's rule is
// inferCSVColumnType in web/src/lib/csvImportModel.ts).
func workspaceImportCSVDateAlone(value string) bool {
	if match := workspaceImportCSVYearMonthPattern.FindStringSubmatch(value); match != nil && match[1][:2] != "19" && match[1][:2] != "20" {
		return false
	}
	_, ok := workspaceImportCSVDateTime(value)
	return ok
}

// workspaceImportCSVBareURL is whether a cell is a web address written
// without its scheme: a name whose host ends in a top-level domain the web has
// (graphTopLevelDomain) — "example.com", "x.dev", "archive.zip",
// "2019-memo.md" — not a file's name whose ending is none ("notes.txt",
// "report.pdf"), as Notion's CSV import reads a column (seen 2026-12-05,
// twice; the screen's rule is web/src/lib/csvImportModel.ts).
func workspaceImportCSVBareURL(value string) bool {
	if !workspaceImportCSVBareURLPattern.MatchString(value) {
		return false
	}
	host := value
	if end := strings.IndexAny(host, ":/?#"); end >= 0 {
		host = host[:end]
	}
	dot := strings.LastIndex(host, ".")
	return dot > 0 && graphTopLevelDomain(strings.ToLower(host[dot+1:]))
}

// parseWorkspaceImportCSVNumber reads a cell's number: an optional sign,
// digits and a point, its commas read as workspaceImportCSVNumberText reads
// them for an importer who writes a decimal comma or not, a percent its number ("12%" is 12,
// as Notion's CSV window keeps it, seen 2026-11-12), in any script's digits
// (asciiDigitsText); and a currency as a readable export writes one, its
// sign or code before it ("₩19,500", "-US$12.50", "SGD 1,234.50",
// "₿-1,234.567", workspace_export_document_numbers.go), which Notion's merge
// leaves empty (seen 2026-11-29).
func parseWorkspaceImportCSVNumber(value string, decimalComma bool) (float64, bool) {
	normalized := strings.TrimSpace(asciiDigitsText(value))
	// An amount as a ZIP's currency column holds one ("SGD320.00", "CHF -12.25"),
	// written in English; one who writes a decimal comma reads its point as theirs.
	if number, _, ok := workspaceImportCSVAmount(normalized); ok && !decimalComma {
		return number, true
	}
	if match := workspaceImportCSVCurrencyPattern.FindStringSubmatch(normalized); match != nil {
		if match[1] != "" && match[2] != "" {
			return 0, false
		}
		normalized = match[1] + match[2] + match[3]
	}
	normalized, ok := workspaceImportCSVNumberText(strings.TrimSuffix(normalized, "%"), decimalComma)
	if !ok || !workspaceImportCSVNumberPattern.MatchString(normalized) {
		return 0, false
	}
	parsed, err := strconv.ParseFloat(normalized, 64)
	return parsed, err == nil
}

// workspaceImportCSVPercentValue is a cell of a column of percents as Notion's
// ZIP import keeps it: a fraction, "12%" 0.12 (seen 2026-11-12).
func workspaceImportCSVPercentValue(value string, decimalComma bool) (json.RawMessage, bool) {
	number, ok := parseWorkspaceImportCSVNumber(value, decimalComma)
	if !ok {
		return nil, false
	}
	parsed, err := strconv.ParseFloat(strconv.FormatFloat(number/100, 'g', 15, 64), 64)
	if err != nil {
		return nil, false
	}
	encoded, err := json.Marshal(parsed)
	return encoded, err == nil
}

// workspaceImportCSVURL is a URL cell as Notion's CSV window keeps it: one
// without a scheme gets "https://" ("example.com", seen 2026-11-12); a CSV in
// a ZIP keeps it as written.
func workspaceImportCSVURL(value string) string {
	url := strings.TrimSpace(value)
	if url == "" || workspaceImportCSVURLSchemePattern.MatchString(url) {
		return url
	}
	return "https://" + url
}

// workspaceImportCSVCheckboxWords are the words that make a column a checkbox
// by themselves, spelled as a checkbox is written out. The others a chosen
// checkbox reads (parseWorkspaceImportCSVBoolean) — a mark or a letter, "x",
// "y", "on", "YES" — may as well be a cell's words, which a box would lose,
// so a column of them stays text (csvImportModel.ts CHECKBOX_WORDS is the
// same).
var workspaceImportCSVCheckboxWords = map[string]bool{
	"true": true, "True": true, "yes": true, "Yes": true, "checked": true,
	"false": true, "False": true, "no": true, "No": true, "unchecked": true,
}

func parseWorkspaceImportCSVBoolean(value string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes", "y", "1", "checked", "check", "x", "on":
		return true, true
	case "false", "no", "n", "0", "unchecked", "off":
		return false, true
	default:
		return false, false
	}
}

// workspaceImportCSVDateTime reads a cell's day, or its day and time, as
// Notion's import reads a date column (seen 2026-11-12): a year-first day with
// dashes or slashes, or a month-first one with slashes (day-first when it
// can't be month-first), each with or without a 24-hour time after a space —
// or after a "T" — kept to the minute and on the reader's clock; a time
// written with its zone keeps it; a day written as Notion's export writes it
// ("November 1, 2026", or without the comma); a day before an abbreviated
// month, with spaces or dashes ("5 Jan 2027", "05-Jan-2027", seen
// 2026-12-01); a day with slashes and a two-digit year ("12/31/99", "13/1/27");
// a year and month ("2019-02"), the month's first day. A month spelled out
// after its day ("5 January 2027"), an abbreviated one before it ("Jan 5,
// 2027"), a Korean date, dots and a 12-hour time are not among them.
func workspaceImportCSVDateTime(value string) (string, bool) {
	raw := strings.TrimSpace(value)
	if match := workspaceImportCSVYearMonthPattern.FindStringSubmatch(raw); match != nil {
		return workspaceImportCSVDateFromParts(workspaceImportCSVInt(match[1]), workspaceImportCSVInt(match[2]), 1)
	}
	if workspaceImportCSVShortYearPattern.MatchString(raw) {
		day, _ := workspaceImportCSVNumbersOfDay(raw)
		read := cmp.Or(day.monthFirst(), day.dayFirst())
		return read, read != ""
	}
	if match := workspaceImportCSVFullMonthPattern.FindStringSubmatch(raw); match != nil {
		parsed, err := time.Parse("January 2 2006", match[1]+" "+match[2]+" "+match[3])
		return parsed.Format(time.DateOnly), err == nil
	}
	if match := workspaceImportCSVDayShortMonthPattern.FindStringSubmatch(raw); match != nil && match[2] == match[4] {
		parsed, err := time.Parse("2 Jan 2006", match[1]+" "+match[3]+" "+match[5])
		return parsed.Format(time.DateOnly), err == nil
	}
	match := workspaceImportCSVDashDateTimePattern.FindStringSubmatch(raw)
	if match == nil {
		match = workspaceImportCSVSlashYearDateTime.FindStringSubmatch(raw)
	}
	day, ok := "", false
	if match != nil {
		day, ok = workspaceImportCSVDateFromParts(workspaceImportCSVInt(match[1]), workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3]))
	} else if match = workspaceImportCSVSlashDateTimePattern.FindStringSubmatch(raw); match != nil {
		first, second, year := workspaceImportCSVInt(match[1]), workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3])
		if day, ok = workspaceImportCSVDateFromParts(year, first, second); !ok {
			day, ok = workspaceImportCSVDateFromParts(year, second, first)
		}
	}
	if !ok {
		return "", false
	}
	if match[4] == "" {
		return day, true
	}
	hour, minute := workspaceImportCSVInt(match[4]), workspaceImportCSVInt(match[5])
	if hour > 23 || minute > 59 {
		return "", false
	}
	clock := fmt.Sprintf("%sT%02d:%02d", day, hour, minute)
	if len(match) < 8 || match[7] == "" {
		return clock, true
	}
	zone := strings.ToUpper(match[7])
	if zone != "Z" && !strings.Contains(zone, ":") {
		zone = zone[:3] + ":" + zone[3:]
	}
	return clock + ":00" + zone, true
}

func workspaceImportCSVInt(text string) int {
	number, _ := strconv.Atoi(text)
	return number
}

// parseWorkspaceImportCSVDate reads a cell's day, as a column chosen as a
// date takes one the import doesn't infer a date from: a Korean or year-first
// date ("2021. 3. 5." as Korean spreadsheets write one too); a month-first
// one, or a day-first one when it can't be month-first; a month's name, whole
// or shortened ("Sept 5, 2027", "Jan. 5, 2027"); an ISO time's day.
func parseWorkspaceImportCSVDate(value string) (string, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" || workspaceImportCSVDigitsPattern.MatchString(raw) {
		return "", false
	}
	for _, candidate := range []struct {
		pattern *regexp.Regexp
		order   string
	}{
		{workspaceImportCSVKoreanDatePattern, "ymd"},
		{workspaceImportCSVYMDPattern, "ymd"},
		{workspaceImportCSVUSDatePattern, "mdy"},
	} {
		match := candidate.pattern.FindStringSubmatch(raw)
		if match == nil {
			continue
		}
		first, second, third := workspaceImportCSVInt(match[1]), workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3])
		year, month, day := first, second, third
		if candidate.order == "mdy" {
			month, day, year = first, second, fullYear(match[3])
		}
		if result, ok := workspaceImportCSVDateFromParts(year, month, day); ok {
			return result, true
		}
		// A date that can't be month-first is read day-first, as Notion
		// reads "13/02/2026" (seen 2026-10-01).
		if candidate.order == "mdy" {
			return workspaceImportCSVDateFromParts(year, day, month)
		}
		return "", false
	}
	if match := workspaceImportCSVMonthDayPattern.FindStringSubmatch(raw); match != nil {
		return workspaceImportCSVDateFromParts(workspaceImportCSVInt(match[3]), workspaceImportCSVMonth(match[1]), workspaceImportCSVInt(match[2]))
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed.Format(time.DateOnly), true
	}
	return "", false
}

// workspaceImportCSVMonth is the month an English word names, whole or by its
// first three letters, "Sept" too; 0 for another word.
func workspaceImportCSVMonth(word string) int {
	for month := time.January; month <= time.December; month++ {
		if name := month.String(); strings.EqualFold(word, name) || strings.EqualFold(word, name[:3]) || strings.EqualFold(word, "Sept") && month == time.September {
			return int(month)
		}
	}
	return 0
}

// workspaceImportCSVISODay is the day a cell of a year alone, of eight digits
// or of an ISO week names: the year's first, that day and the week's Monday
// ("2019", "20211102", "2027-W01").
func workspaceImportCSVISODay(raw string) (string, bool) {
	match := workspaceImportCSVISODayPattern.FindStringSubmatch(raw)
	if match == nil {
		return "", false
	}
	year, week := workspaceImportCSVInt(match[1]), workspaceImportCSVInt(match[4])
	switch {
	case match[2] != "":
		return workspaceImportCSVDateFromParts(year, workspaceImportCSVInt(match[2]), workspaceImportCSVInt(match[3]))
	case match[4] == "":
		return workspaceImportCSVDateFromParts(year, 1, 1)
	}
	// The year's first week is the one 4 January is in.
	fourth := time.Date(year, time.January, 4, 0, 0, 0, 0, time.UTC)
	monday := fourth.AddDate(0, 0, (week-1)*7-(int(fourth.Weekday())+6)%7)
	if inYear, inWeek := monday.ISOWeek(); inYear != year || inWeek != week {
		return "", false
	}
	return monday.Format(time.DateOnly), true
}

func workspaceImportCSVDateFromParts(year, month, day int) (string, bool) {
	parsed := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if parsed.Year() != year || int(parsed.Month()) != month || parsed.Day() != day {
		return "", false
	}
	return parsed.Format(time.DateOnly), true
}
