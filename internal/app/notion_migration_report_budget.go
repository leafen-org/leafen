package app

// A migration's report is read whole and written whole at each of its steps,
// merged with what the person changed on it (notion_migration_report_merge.go),
// so the whole of it stays within a part of what one change of a page reads
// (some 20,000 blocks) and takes (4 MB of Markdown). The lists that grow
// with a move's plan are cut, as the report's groups are, and the rest
// counted: its structure changes, its preserved values, the properties it
// moved aside and their values, and the items of a section's groups. A
// report past them stopped at the step that took its page past what one
// change reads, and a run resumed stopped there again, before its templates
// and its rows' Notion records; written again in another language, it
// stopped at half that. A property moved aside keeps all its values in its
// database's Deleted properties, and the plan keeps every change it makes;
// the report shows the first of them.

const (
	// notionMigrationReportListShown is how many structure changes,
	// preserved values or properties moved aside the report lists.
	notionMigrationReportListShown = 1000
	// notionMigrationReportValuesShown is how many values of the properties
	// moved aside the report lists in all, each at most
	// notionMigrationReportValues, and notionMigrationReportValueBytes the
	// most Markdown their lines take.
	notionMigrationReportValuesShown = 3000
	notionMigrationReportValueBytes  = 1 << 20
	// notionMigrationReportGroupItemsShown is how many items a section's
	// groups list in all, each at most notionMigrationReportGroupShown, and
	// notionMigrationReportGroupsShown how many groups it says.
	notionMigrationReportGroupItemsShown = 2000
	notionMigrationReportGroupsShown     = 1000
)

// writeNotionMigrationReportList writes items as a list, the first
// notionMigrationReportListShown of them, the rest counted in more with those
// closed to some who read the report (unsaid).
func writeNotionMigrationReportList(line func(string, ...any), more string, items []string, unsaid int) {
	shown := min(len(items), notionMigrationReportListShown)
	for _, item := range items[:shown] {
		line("- %s", item)
	}
	if rest := len(items) - shown + unsaid; rest > 0 {
		line("- "+more, rest)
	}
}

// notionMigrationReportValuesFor is how many of each property's value lines
// the report lists: a line of each in turn, the first of every property, then
// the second, while the lines in all stay within notionMigrationReportValuesShown
// and notionMigrationReportValueBytes.
func notionMigrationReportValuesFor(lines [][]string) []int {
	shown := make([]int, len(lines))
	count, bytes := 0, 0
	for round := 0; round < notionMigrationReportValues; round++ {
		added := false
		for index, values := range lines {
			if round >= len(values) {
				continue
			}
			if count == notionMigrationReportValuesShown || bytes+len(values[round])+1 > notionMigrationReportValueBytes {
				return shown
			}
			shown[index]++
			count, bytes, added = count+1, bytes+len(values[round])+1, true
		}
		if !added {
			break
		}
	}
	return shown
}
