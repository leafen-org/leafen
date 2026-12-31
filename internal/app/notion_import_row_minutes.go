package app

import "time"

// notionImportRowMinutes keeps the order of the rows Notion made in one
// minute. Notion's API gives a row's created time to the minute (seen
// 2026-11-12: six rows made a second apart all came as 11:33:00.000Z) and
// lists a database's rows newest first, by the time it keeps to the
// millisecond. The rows of one minute take created times in the order it
// lists them, the newest at the minute's end: the first 59 a second apart
// (…:59.999, …:58.999 … …:01.999), the rest in its first second a
// millisecond apart (…:00.999 down) — SQL reads a created time to the
// second, so ORDER BY createdTime keeps their order as Notion's own SQL,
// which has the real seconds, does (2026-11-16: a millisecond apart, the
// 80 rows of a synthetic import all read …:59 and the sort lost their
// order). A view with no row placed, which shows the newest first, and a
// sort by created time show them as Notion does, and each keeps the minute
// Notion gave. A connection's API gives no row's real second.
// A time finer than the minute, which Notion doesn't give but a source may,
// stays as it is, and no row's is later than, or the same as, that of a row
// listed before it with a time no earlier: such a row steps back to a
// millisecond before the last one's, so rows that tie keep the order they are
// listed in too, rather than the one their ids happen to give
// (databaseNaturalOrder breaks a created-time tie by id), and so do the rows
// after them (2026-12-30: of five rows made at once, the last ones stepped back
// past a row made two milliseconds before them), each within its minute. It
// runs on across a database's pages of rows, kept with the import's place in
// them.
type notionImportRowMinutes struct {
	Minute string `json:"minute,omitempty"`
	Count  int    `json:"count,omitempty"`
	// Listed is the last row's time as its source gives it, and Taken the one
	// it took, in milliseconds.
	Listed int64 `json:"listed,omitzero"`
	Taken  int64 `json:"taken,omitzero"`
}

// created is the created time a row of the run takes.
func (minutes *notionImportRowMinutes) created(at time.Time) time.Time {
	at = at.UTC()
	if minutes == nil {
		return at
	}
	taken := minutes.within(at)
	if minutes.Listed != 0 && at.UnixMilli() <= minutes.Listed && taken.UnixMilli() >= minutes.Taken {
		taken = time.UnixMilli(max(minutes.Taken-1, at.Truncate(time.Minute).UnixMilli())).UTC()
	}
	minutes.Listed, minutes.Taken = at.UnixMilli(), taken.UnixMilli()
	return taken
}

// within is the time a row takes in its minute, among those of its minute
// alone.
func (minutes *notionImportRowMinutes) within(at time.Time) time.Time {
	if !at.Equal(at.Truncate(time.Minute)) {
		return at
	}
	minute := at.Format(time.RFC3339)
	if minute != minutes.Minute {
		minutes.Minute, minutes.Count = minute, 0
	}
	newer := minutes.Count
	minutes.Count++
	if newer < 59 {
		return at.Add(time.Duration(59-newer)*time.Second + 999*time.Millisecond)
	}
	// Past its first second's milliseconds, rows share its first one.
	return at.Add(time.Duration(max(999-(newer-59), 0)) * time.Millisecond)
}
