package app

import (
	"slices"
	"strings"
)

// notionMigrationViewLeftKinds is what a view's reading can leave
// (notionMigrationViewFormat.Left) by the kind the import screen, the report
// and the agent's status count it under: a board's columns or another
// view's groups (groups), a board's heads' calculation (group_counts), a
// table's wrap, a table's or a timeline's foot calculations, a form's
// questions and a view's rows' order (rows). They count by this one table:
// what a reading leaves that it doesn't name counts under its own name
// (notionMigrationViewLeftOthers), so nothing left goes unsaid.
var notionMigrationViewLeftKinds = []struct {
	left, kind string
	// of says whether a view of a layout, grouped or not, has the kind; the
	// rows' order goes by its database (notionMigrationFormatsLeftAll).
	of func(layout string, grouped bool) bool
	// unread lists it for a view no reading read, as what Notion's API
	// doesn't give and a reading brings; with names the kind whose line it
	// is said in then, where the view has that line too
	// (notionMigrationJoinUnread). A board's heads' calculation is in its
	// board line before a reading, with the counts it shows in their place.
	unread bool
	with   string
	// none says the reading holds nothing of it to match, so it is matched;
	// unknown, that it didn't read it, so it is still not read.
	none, unknown func(notionMigrationViewRead) bool
}{
	{left: "groups", kind: graphViewTypeBoard, unread: true, of: func(layout string, _ bool) bool { return layout == graphViewTypeBoard },
		none: func(read notionMigrationViewRead) bool { return read.Groups == nil }},
	{left: "groups", kind: "groups", unread: true, of: func(layout string, grouped bool) bool { return layout != graphViewTypeBoard && grouped },
		none: func(read notionMigrationViewRead) bool { return read.Groups == nil }},
	{left: "group_counts", kind: "group_calculation", of: func(layout string, _ bool) bool { return layout == graphViewTypeBoard }},
	{left: "wrap", kind: "wrap", unread: true, of: func(layout string, _ bool) bool { return layout == graphViewTypeTable },
		none: func(read notionMigrationViewRead) bool { return read.Wrap == nil }},
	// A table's in its wrap line before a reading, a timeline's a line of its own.
	{left: "calculations", kind: "calculations", unread: true, with: "wrap",
		of: func(layout string, _ bool) bool {
			return layout == graphViewTypeTable || layout == graphViewTypeTimeline
		}},
	// A form's checkbox labels go with its questions.
	{left: "questions", kind: graphViewTypeForm, unread: true, of: func(layout string, _ bool) bool { return layout == graphViewTypeForm },
		unknown: func(read notionMigrationViewRead) bool { return len(read.Form) == 0 || string(read.Form) == "null" }},
	{left: "rows", kind: "row_order", unread: true,
		none: func(read notionMigrationViewRead) bool {
			return read.Rows == nil && read.RowsOf == "" && !read.RowsNotTaken
		}},
}

// notionMigrationLeftWhenUnread says whether a kind is listed for what no
// reading read.
func notionMigrationLeftWhenUnread(kind string) bool {
	for _, view := range notionMigrationViewLeftKinds {
		if view.kind == kind {
			return view.unread
		}
	}
	return true
}

// notionMigrationJoinUnread is what one view left, each kind no reading read
// that names another (with) said in that one's line where the view has it,
// unread too: a table no reading read is one line for its wrap and its foot
// calculations, as a board's line holds its heads' counts, rather than a line
// more for each table (a kind it joins comes before it in the table).
func notionMigrationJoinUnread(view []leafenMCPNotionFormatLeft) []leafenMCPNotionFormatLeft {
	lines := []leafenMCPNotionFormatLeft{}
	for _, item := range view {
		with := ""
		for _, kind := range notionMigrationViewLeftKinds {
			if kind.kind == item.Kind {
				with = kind.with
			}
		}
		at := slices.IndexFunc(lines, func(line leafenMCPNotionFormatLeft) bool { return line.Kind == with && line.Reason == "not_read" })
		if with == "" || item.Reason != "not_read" || at < 0 {
			lines = append(lines, item)
			continue
		}
		lines[at].Settings = slices.Concat(lines[at].Settings, item.Settings)
	}
	return lines
}

// notionMigrationFormatsLeftJoined is the kinds a line is said for beside its
// own: each that names it (with) whose settings it holds.
func notionMigrationFormatsLeftJoined(item leafenMCPNotionFormatLeft) []string {
	joined := []string{}
	for _, kind := range notionMigrationViewLeftKinds {
		settings := notionMigrationFormatSettings[kind.kind]
		if kind.with == item.Kind && len(settings) > 0 && !slices.ContainsFunc(settings, func(setting string) bool {
			return !slices.Contains(item.Settings, setting)
		}) {
			joined = append(joined, kind.kind)
		}
	}
	return joined
}

// notionMigrationFormatsLeftKindsOf is the kinds a line counts under: its
// own, and the ones said in it (a table no reading read: its wrap and its
// foot calculations).
func notionMigrationFormatsLeftKindsOf(item leafenMCPNotionFormatLeft) []string {
	return append([]string{item.Kind}, notionMigrationFormatsLeftJoined(item)...)
}

// notionMigrationFormatsLeftWords is the name of the words the report says a
// line in: its kind's, or for one said for others too, its kinds joined by
// "+" ("wrap+calculations").
func notionMigrationFormatsLeftWords(item leafenMCPNotionFormatLeft) string {
	return strings.Join(notionMigrationFormatsLeftKindsOf(item), "+")
}

// notionMigrationFormatsLeftWordsIn is the order lines count in: each kind
// in notionMigrationFormatsLeftKindsIn, each followed by the words of the
// lines said for it and others too ("wrap", then "wrap+calculations").
func notionMigrationFormatsLeftWordsIn(left []leafenMCPNotionFormatLeft) []string {
	joined := map[string][]string{}
	for _, item := range left {
		if words := notionMigrationFormatsLeftWords(item); words != item.Kind && !slices.Contains(joined[item.Kind], words) {
			joined[item.Kind] = append(joined[item.Kind], words)
		}
	}
	order := []string{}
	for _, kind := range notionMigrationFormatsLeftKindsIn(left) {
		order = append(append(order, kind), joined[kind]...)
	}
	return order
}
