package app

import (
	"errors"
	"strings"
	"time"
)

// A date's time kept on no clock of its own — one the screen saved as a
// wall-clock time alone before it wrote the writer's offset, or a CSV kept
// so — is the moment it names on its reader's clock, wherever a query reads
// it: a person's screen and an agent read it on the query's own time zone,
// and a Public API connection on its person's, the clock its page reads show
// that time on (notionReaderClock). Read as UTC's, the API's filters and
// sorts put such a time nine hours off the one its row page gave a reader in
// Seoul (2026-11-29: "2026-12-04T08:00" read back as 08:00+09:00, yet left
// out by "before 09:00+09:00" and sorted after 10:00+09:00). A query's days
// stay its own: the API's are UTC's ("05:00+09:00" on the 4th equals the
// 3rd), so such a time
// falls on the UTC day of its moment there, as one written with the
// reader's offset does. And a sort orders such a time by its moment among
// times with an offset or a zone, rather than by its text beside their UTC
// instants (the screen's sort too, queryDatePolicy.ts dateSortKey), and a day
// alone by the moment its day starts on the query's own clock, whose days its
// filters read: the screen's at the viewer's midnight, the API's at UTC's
// (in Seoul, "2026-12-04" comes before 12-04T00:30+09:00 and ties with
// 12-04T00:00+09:00 on the screen, after 12-04T08:00+09:00 and tying with
// 12-04T00:00Z in the API, rows that tie keeping their own order either
// way).

// onClock is the reading with times kept on no clock read on clock, named
// apart in the query's hash: rows kept for a reading on one clock are never
// another's.
func (mentions databaseQueryMentions) onClock(clock *time.Location) databaseQueryMentions {
	if clock != nil {
		mentions.clock = clock
		mentions.key += "@" + clock.String()
	}
	return mentions
}

// floatingClock is the clock the reading reads a time kept on no clock on,
// else the query's own (days).
func (reading *databaseQueryMentionReading) floatingClock(days *time.Location) *time.Location {
	if reading == nil || reading.clock == nil {
		return days
	}
	return reading.clock
}

// databaseQueryWallTime reads a time written with no offset as the moment it
// names on clock; false for a day alone, a time with an offset or Z, or
// anything else.
func databaseQueryWallTime(text string, clock *time.Location) (time.Time, bool) {
	text = strings.TrimSpace(text)
	if !strings.Contains(text, "T") {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02T15:04"} {
		if at, err := time.ParseInLocation(layout, text, clock); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}

// databaseQueryFloatingMoment is a date value with its times kept on no clock
// written as their moments on the reader's clock, where that clock is not the
// query's own (days); a value with a zone of its own, or on the query's own
// clock, stays as it is.
func databaseQueryFloatingMoment(value any, clock, days *time.Location) any {
	if clock == nil || days == nil || clock.String() == days.String() {
		return value
	}
	moment := func(part any) (any, bool) {
		text, _ := part.(string)
		if at, ok := databaseQueryWallTime(text, clock); ok {
			return at.Format(time.RFC3339Nano), true
		}
		return part, false
	}
	if text, ok := value.(string); ok {
		read, _ := moment(text)
		return read
	}
	object, ok := value.(map[string]any)
	if !ok {
		return value
	}
	if zone, _ := object["timeZone"].(string); zone != "" {
		return value
	}
	start, movedStart := moment(object["start"])
	end, movedEnd := moment(object["end"])
	if !movedStart && !movedEnd {
		return value
	}
	read := make(map[string]any, len(object))
	for key, item := range object {
		read[key] = item
	}
	read["start"] = start
	if movedEnd {
		read["end"] = end
	}
	return read
}

// databaseQueryMomentLayout writes a moment in UTC to the millisecond, all three digits of
// it whether or not they are zeros. Without its last zeros .5 of a second read as 5, before
// .12 as 12, and a whole second came after all within it: rows made within one second
// sorted out of the order they were made in.
const databaseQueryMomentLayout = "2006-01-02T15:04:05.000Z"

// databaseQueryDateSortKey is a date's key in a sort: a time with an offset
// or Z, one on a zone of its own and one kept on no clock (read on clock) by
// the moment it names, in UTC, and a day alone by the moment it starts on
// days, the query's own clock. A nil clock reads a time kept on no clock by
// its text, and nil days a day by its text, so it sorts at its UTC start.
// Keys compare as text, so a moment's is written with all its digits
// (databaseQueryMomentLayout), as the screen writes its own
// (queryDatePolicy.ts dateSortKey).
func databaseQueryDateSortKey(value any, clock, days *time.Location) string {
	raw := strings.TrimSpace(databaseQueryDateString(value))
	if raw == "" {
		return ""
	}
	if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return parsed.UTC().Format(databaseQueryMomentLayout)
	}
	if days != nil {
		if start, err := time.ParseInLocation(time.DateOnly, raw, days); err == nil {
			return start.UTC().Format(databaseQueryMomentLayout)
		}
	}
	if at, err := databaseQueryZonedMoment(value, raw); err == nil {
		return at.UTC().Format(databaseQueryMomentLayout)
	}
	if clock != nil {
		if at, ok := databaseQueryWallTime(raw, clock); ok {
			return at.UTC().Format(databaseQueryMomentLayout)
		}
	}
	return raw
}

// databaseQueryZonedMoment is the moment a date's time kept on a time zone of
// its own ({start, timeZone}, as the screen writes one) names there, raw being
// the part read; an error for a day alone, a time with an offset, no zone or
// one that is no zone. Its day in a query is that moment's on the query's
// clock (databaseQueryDateKey): 12-03T23:00 Los Angeles equals the 4th in
// the API's UTC days and on a Seoul screen, 12-04T07:00 Seoul the 3rd in
// the API.
func databaseQueryZonedMoment(value any, raw string) (time.Time, error) {
	object, _ := value.(map[string]any)
	zone, _ := object["timeZone"].(string)
	if zone == "" {
		return time.Time{}, errDatabaseQueryNoZone
	}
	own, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, err
	}
	if at, ok := databaseQueryWallTime(raw, own); ok {
		return at, nil
	}
	return time.Time{}, errDatabaseQueryNoZone
}

var errDatabaseQueryNoZone = errors.New("no time on a zone of its own")

// databaseQuerySortDays is the clock a sort starts a day alone on: the
// query's own, which its plan gives the row's formulas as their time zone
// for each row it reads (evaluateDatabaseQueryRow); nil before that.
func databaseQuerySortDays(context databaseQueryContext) *time.Location {
	return context.FormulaTime.Location
}
