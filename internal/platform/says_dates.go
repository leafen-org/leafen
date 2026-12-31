package platform

import (
	"context"
	"fmt"
	"maps"
	"strings"
	"time"
	"unicode"

	"leafen.org/leafen/internal/datewords"
)

// A date among what fills an app's words ({"when": {"from": "…", "to": "…"}}).
// The app says when, and Leafen writes it for whom the words go to: in the
// language the words are in, on their clock, in the format they have their days
// in. An app knows none of the three of anyone but whom its run is for, and
// isn't told them.
//
// A time is said as an account's own clock reads it, and names no clock, as
// every other time Leafen tells them. Someone with no account is said it on the
// clock the app gives ("timeZone"), such as the one their browser had as they
// booked; where it gives none, as it was written, and by how far that is from
// UTC, or they would take it for theirs. An app may have the clock named, to
// whomever it is said ("timeZoneName"): who meets someone far away, or reads a
// mail on the way there, knows then whose ten o'clock it is.

// dateValue is such a date.
type dateValue struct {
	from, to time.Time
	// timed says they are times: else days, both among those it is of.
	timed bool
	style datewords.Style
	// zone is the clock for someone with no account, nil for none given.
	zone *time.Location
	// names is how a time names the clock it is on: "long" by what it is
	// called, "shortOffset" by its distance from UTC, "" where it doesn't.
	names string
}

const dateTakes = `a date is {"from"} with its "to", "style" ("full", "long", "medium" or "short"), "timeZone" and "timeZoneName" ("long" or "shortOffset"), if any: ` +
	`a day such as 2026-12-24, or a time with its zone such as 2026-12-24T09:00:00+09:00, "to" of the same kind and not before "from"`

// readDate reads a date an app fills words with, or says what is wrong with it.
func readDate(name string, given map[string]any) (dateValue, error) {
	wrong := saysNo(reasonRequest, "values.%s: %s", name, dateTakes)
	date, texts := dateValue{style: datewords.Long}, map[string]string{}
	for field, value := range given {
		text, is := value.(string)
		switch field {
		case "from", "to", "style", "timeZone", "timeZoneName":
		default:
			return date, saysNo(reasonRequest, "values.%s takes no %q: %s", name, field, dateTakes)
		}
		if !is || text == "" {
			return date, wrong
		}
		texts[field] = text
	}
	read := func(text string) (at time.Time, timed bool, err error) {
		if day, err := time.Parse(time.DateOnly, text); err == nil {
			return day, false, nil
		}
		at, err = time.Parse(time.RFC3339, text)
		return at, true, err
	}
	var err error
	if date.from, date.timed, err = read(texts["from"]); err != nil {
		return date, wrong
	}
	date.to = date.from
	if text := texts["to"]; text != "" {
		timed := false
		if date.to, timed, err = read(text); err != nil || timed != date.timed || date.to.Before(date.from) {
			return date, wrong
		}
	}
	if style := texts["style"]; style != "" {
		if date.style = datewords.Style(style); !date.style.Known() {
			return date, wrong
		}
	}
	if date.names = texts["timeZoneName"]; date.names != "" && date.names != "long" && date.names != "shortOffset" {
		return date, wrong
	}
	if zone := texts["timeZone"]; zone != "" {
		// "Local" is the server's own clock, which is no one's name for theirs.
		if date.zone, err = time.LoadLocation(zone); err != nil || strings.EqualFold(zone, "local") {
			return date, saysNo(reasonRequest, "values.%s: timeZone must be a zone such as Asia/Seoul", name)
		}
	}
	return date, nil
}

// dateReader is how whoever words go to has their dates: on the clock of
// their account, nil for none, and in the format they chose for theirs.
type dateReader struct {
	clock  *time.Location
	format string
}

// datesOf is how one of the app's people has their dates, as their settings
// say now.
func (service *Service) datesOf(ctx context.Context, userID string) dateReader {
	reader := dateReader{clock: time.Local}
	if service.checks.Clock != nil {
		reader.clock = service.checks.Clock(ctx, userID)
	}
	if service.checks.DateFormat != nil {
		reader.format = service.checks.DateFormat(ctx, userID)
	}
	return reader
}

// words is the date for its reader, in a language of Leafen's.
func (date dateValue) words(reader dateReader, language string) string {
	written, from, to, named := datewords.In(language), date.from, date.to, ""
	if date.timed {
		clock := reader.clock
		if clock == nil {
			clock = date.zone
		}
		if clock == nil {
			// Its end on the clock its start was written on.
			_, seconds := from.Zone()
			clock = time.FixedZone("", seconds)
			date.names = "shortOffset"
		}
		from, to = from.In(clock), to.In(clock)
		if date.names != "" {
			name := datewords.Offset
			if date.names == "long" {
				name = written.Zone
			}
			// Till after the clocks were changed, both are said.
			first, last := name(from), name(to)
			if last != first {
				first += written.Apart() + last
			}
			named = " (" + first + ")"
		}
	}
	day, own := written.Formatted(from, reader.format)
	if !own {
		if date.timed {
			return written.Moments(from, to, date.style) + named
		}
		return written.Days(from, to, date.style)
	}
	last, _ := written.Formatted(to, reader.format)
	oneDay := from.Format(time.DateOnly) == to.Format(time.DateOnly)
	switch {
	case !date.timed && oneDay:
		return day
	case !date.timed:
		return day + written.Apart() + last
	case oneDay:
		return day + " " + written.Clocks(from, to) + named
	}
	return day + " " + written.Clock(from) + written.Apart() + last + " " + written.Clock(to) + named
}

// hasDates says whether a date is among what fills an app's words.
func hasDates(values map[string]any) bool {
	for _, value := range values {
		if _, is := value.(map[string]any); is {
			return true
		}
	}
	return false
}

// dated are the values that fill words, each date among them written for whom
// the words go to. onLine leaves out what isn't seen in it (the marks that keep
// some languages' figures in their order), for words that stand on one line,
// where each such mark is taken for a space.
func dated(values map[string]any, reader dateReader, language string, onLine bool) map[string]any {
	if !hasDates(values) {
		return values
	}
	all := maps.Clone(values)
	for name, value := range all {
		given, is := value.(map[string]any)
		if !is {
			continue
		}
		date, err := readDate(name, given)
		if err != nil {
			// Held to the rules before (saidAsked.check).
			all[name] = fmt.Sprint(given["from"])
			continue
		}
		said := date.words(reader, language)
		if onLine {
			said = strings.Map(func(letter rune) rune {
				if unicode.Is(unicode.Cf, letter) && letter != '\u200c' && letter != '\u200d' {
					return -1
				}
				return letter
			}, said)
		}
		all[name] = said
	}
	return all
}

// questionWorded is what an app's reading action answers for a question to its
// person (agentAction.Asks): lines in their language, whose {{name}} places the
// values fill, where it gives any. Of lines given with none, nothing is a place.
type questionWorded struct {
	Does    string         `json:"does"`
	Details []string       `json:"details"`
	Values  map[string]any `json:"values,omitempty"`
}

// fillQuestion fills a question's lines. The app was told its person's language
// and wrote them in it, or where it has none of it in English, as its words are
// read (ui/locales): so are the dates in them.
func (service *Service) fillQuestion(ctx context.Context, app *installed, userID, language string, worded *questionWorded) error {
	if len(worded.Values) == 0 {
		return nil
	}
	if err := checkValues(worded.Values); err != nil {
		return err
	}
	own, held, err := service.localeIn(ctx, app, language)
	if err != nil {
		return err
	}
	if language = "en"; held {
		language = own.language
	}
	values := dated(worded.Values, service.datesOf(ctx, userID), language, true)
	worded.Does = filled(worded.Does, values)
	for index, line := range worded.Details {
		worded.Details[index] = filled(line, values)
	}
	return nil
}
