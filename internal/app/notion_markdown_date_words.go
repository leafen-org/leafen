package app

import (
	"html"
	"regexp"
	"slices"
	"strings"
)

// A date's tag in Markdown — <date …>, and "v1"'s <mention-date …> — whose
// day, clock or time zone can't be read is no date mention: what it names
// stays in the text as words, and one naming nothing goes, so nobody reads
// the tag or a time in a zone it didn't name. Every write's Markdown is read
// here — a page's body, made or changed, a title, a value, a comment and a
// suggestion — and says so where its answer has warnings
// (invalid_date_mention). One the page already held stays the mention it is
// when the text it stands in is written, and nothing is said of it
// (notionMarkdownDatesHeld).

// notionMarkdownDateSaid is the code of that warning.
const notionMarkdownDateSaid = "invalid_date_mention"

// notionMarkdownDateMention is the span a date's tag reads as, by its
// attributes named as "v1" names them (start, startTime, end, endTime,
// timeZone): a date mention showing text, or its date when it holds none, or
// what it names as words; one the page held (notionMarkdownDateHeld), the
// mention that wrote the tag.
func notionMarkdownDateMention(attributes map[string]string, text string) graphTextSpan {
	held := false
	for name, value := range attributes {
		if kept, marked := strings.CutPrefix(value, notionMarkdownDateHeld); marked {
			attributes[name], held = kept, true
		}
	}
	start, end, zone, named := notionMarkdownDateSpan(attributes)
	if held {
		// "v1" writes a start never given so (notionMarkdownDate.tag).
		unset := !named || attributes["start"] == "undefined"
		if unset {
			start = strings.TrimPrefix(start, "undefined")
		}
		return graphTextSpan{
			Mention: "date", Text: notionMarkdownDateText(start, end), Date: start, DateEnd: end, DateTimeZone: zone, DateStartUnset: unset,
		}
	}
	if !named || !notionMarkdownDateReads(start, zone) || end != "" && !notionMarkdownDateReads(end, zone) {
		return graphTextSpan{Text: notionMarkdownDateWords(attributes)}
	}
	if text == "" {
		text = notionMentionDatePlainText(start, end)
	}
	return graphTextSpan{Mention: "date", Text: text, Date: start, DateEnd: end, DateTimeZone: zone}
}

// notionMarkdownDateReads tells whether one end of a tag's date reads as a
// day or as a time whose zone is known: its own offset's or the tag's. A
// clock beside its day in one attribute, with neither, is no time anywhere.
func notionMarkdownDateReads(value, zone string) bool {
	if _, ok := parseNotionMentionMoment(value, zone); !ok {
		return false
	}
	if zone != "" || !strings.Contains(value, "T") {
		return true
	}
	return notionMarkdownDateOffset.MatchString(value)
}

var notionMarkdownDateOffset = regexp.MustCompile(`(?:Z|[+-]\d{2}:\d{2})$`)

// notionMarkdownDateWords is what a date's tag names, as words: each end's
// day and clock as written, and the time zone of its clock in parentheses.
func notionMarkdownDateWords(attributes map[string]string) string {
	words := func(parts ...string) string {
		return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return strings.TrimSpace(part) == "" }), " ")
	}
	start, end := words(attributes["start"], attributes["startTime"]), words(attributes["end"], attributes["endTime"])
	named := start
	if start != "" && end != "" {
		named += " → "
	}
	named += end
	if zone := strings.TrimSpace(attributes["timeZone"]); zone != "" && (attributes["startTime"] != "" || attributes["endTime"] != "") {
		named = words(named, "("+zone+")")
	}
	return named
}

// notionMarkdownDateAttributes are a date tag's attributes named as "v1"
// names them, a <date>'s ("v2") among them.
func notionMarkdownDateAttributes(attributes map[string]string) map[string]string {
	named := make(map[string]string, len(attributes))
	for name, value := range attributes {
		switch name {
		case "start-time":
			name = "startTime"
		case "end-time":
			name = "endTime"
		case "time-zone":
			name = "timeZone"
		}
		named[name] = value
	}
	return named
}

// notionMarkdownDateWarning says that a date's tag, by its attributes as
// written, reads as words, false for one that is a date mention.
func notionMarkdownDateWarning(written string) (notionMarkdownWarning, bool) {
	attributes := map[string]string{}
	for _, attribute := range notionMarkdownAttributePattern.FindAllStringSubmatch(written, -1) {
		attributes[attribute[1]] = html.UnescapeString(attribute[2])
	}
	span := notionMarkdownDateMention(notionMarkdownDateAttributes(attributes), "")
	if span.Mention == "date" {
		return notionMarkdownWarning{}, false
	}
	said := "A date mention names no date, so it was left out"
	if span.Text != "" {
		said = "A date mention's date, clock or time zone can't be read, so it stays as text: " + strconvQuoteJS(span.Text)
	}
	return notionMarkdownWarning{Code: notionMarkdownDateSaid, Message: said +
		`. Write <date start="YYYY-MM-DD" start-time="HH:mm" time-zone="IANA_TZ" />, the clock and its zone together or neither.`}, true
}

// dateWords says of a date's tag, by its attributes as written, that it
// reads as words, each time; one of no start is refused or kept as its words
// where it is read (notionMarkdownRepair.check).
func (repair *notionMarkdownRepair) dateWords(name, written string) {
	if name != "date" && name != "mention-date" || !notionMarkdownDateStart.MatchString(written) {
		return
	}
	if warning, words := notionMarkdownDateWarning(written); words {
		repair.parsed = append(repair.parsed, warning)
	}
}

var (
	notionMarkdownDateStart = regexp.MustCompile(`(?:^|\s)start="`)
	// The dates' tags "v1" reads, closed in themselves.
	notionMarkdownDateTags = regexp.MustCompile(`<(?:mention-date|date)((?:\s+[A-Za-z][A-Za-z-]*="[^"]*")+)\s*/>`)
)

// notionMarkdownDateLines is Markdown with each line that holds dates' tags
// outside code that read as words as each gives it, by where their attributes
// stand in it and what is said of them (notionMarkdownDateWarning).
func notionMarkdownDateLines(markdown string, each func(line string, tags []int, said []notionMarkdownWarning) string) string {
	if !strings.Contains(markdown, "<date") && !strings.Contains(markdown, "<mention-date") {
		return markdown
	}
	lines, fence := strings.Split(markdown, "\n"), ""
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if notionMarkdownFenceCloses(trimmed, fence, true) {
				fence = ""
			}
			continue
		}
		if notionMarkdownVersion2Fence(trimmed) {
			fence = notionMarkdownFenceOf(trimmed)
			continue
		}
		tags, said := []int{}, []notionMarkdownWarning{}
		for _, found := range notionMarkdownDateTags.FindAllStringSubmatchIndex(line, -1) {
			if notionMarkdownEscapedAt(line, found[0]) || notionMarkdownInCode(line, found[0]) {
				continue
			}
			if warning, words := notionMarkdownDateWarning(line[found[2]:found[3]]); words {
				tags, said = append(tags, found[2]), append(said, warning)
			}
		}
		if len(tags) > 0 {
			lines[index] = each(line, tags, said)
		}
	}
	return strings.Join(lines, "\n")
}

// notionMarkdownDateWarnings are what Markdown's dates outside code say
// (notionMarkdownDateWarning), "v1"'s writes' warnings.
func notionMarkdownDateWarnings(markdown string) []notionMarkdownWarning {
	warnings := []notionMarkdownWarning(nil)
	notionMarkdownDateLines(markdown, func(line string, _ []int, said []notionMarkdownWarning) string {
		warnings = append(warnings, said...)
		return line
	})
	return warnings
}

// notionMarkdownDateHeld marks, before the first of its attributes' values,
// the tag of a date mention no one can read that the page holds; no text a
// write sends holds the character.
const notionMarkdownDateHeld = "\U000FFFFA"

// notionMarkdownDateMarked is a line whose dates' tags, by where their
// attributes stand, are marked as held where held says so of what is said of
// them.
func notionMarkdownDateMarked(line string, tags []int, said []notionMarkdownWarning, held func(notionMarkdownWarning) bool) string {
	var marked strings.Builder
	at := 0
	for index, tag := range tags {
		if held(said[index]) {
			value := tag + strings.Index(line[tag:], `="`) + len(`="`)
			marked.WriteString(line[at:value] + notionMarkdownDateHeld)
			at = value
		}
	}
	return marked.String() + line[at:]
}

// notionMarkdownDatesBefore is a page's Markdown before a write with every
// date mention in it no one can read marked as held.
func notionMarkdownDatesBefore(markdown string) string {
	return notionMarkdownDateLines(markdown, func(line string, tags []int, said []notionMarkdownWarning) string {
		return notionMarkdownDateMarked(line, tags, said, func(notionMarkdownWarning) bool { return true })
	})
}

// notionMarkdownDatesHeld is a write's Markdown, as written, with the date
// mentions no one can read that its page's (before) held marked as held:
// those of the lines left as they were, then as many others that name the
// same as the page had more.
func notionMarkdownDatesHeld(markdown, before string) string {
	lines, left := map[string]int{}, map[string]int{}
	notionMarkdownDateLines(before, func(line string, _ []int, said []notionMarkdownWarning) string {
		lines[strings.TrimSpace(line)]++
		for _, warning := range said {
			left[warning.Message]++
		}
		return line
	})
	if len(left) == 0 {
		return markdown
	}
	hold := func(warning notionMarkdownWarning) bool {
		held := left[warning.Message] > 0
		if held {
			left[warning.Message]--
		}
		return held
	}
	markdown = notionMarkdownDateLines(markdown, func(line string, tags []int, said []notionMarkdownWarning) string {
		whole := strings.TrimSpace(line)
		if lines[whole] == 0 {
			return line
		}
		lines[whole]--
		return notionMarkdownDateMarked(line, tags, said, hold)
	})
	return notionMarkdownDateLines(markdown, func(line string, tags []int, said []notionMarkdownWarning) string {
		return notionMarkdownDateMarked(line, tags, said, hold)
	})
}
