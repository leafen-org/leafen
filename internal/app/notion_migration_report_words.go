package app

// A migration's report writes the words it takes from the source — a page's,
// a database's, a property's, a view's, an option's or a person's name, a
// file's name, a row's title, a value, the tool's name and what the tool said
// it couldn't carry — as words: a name that reads as an address
// ("notes.md", "Projects/Later.md", "site.com", "someone@example.com") stays
// the name, not a link to an address the page would make of it, and a mark in
// one ("*", "[", "<") stays the mark. The page then reads each line back as
// the run wrote it, so a run again finds the line as its own
// (notion_migration_report_line_key.go), not as one a person changed and
// keeps for good. The agent's status gives the same groups as JSON and takes
// their words as they are (notionMigrationPlainWords).

// notionMigrationReportWords writes words from the source in a report line.
func notionMigrationReportWords(words string) string {
	return notionMarkdownUnlinkedText(words, notionMarkdownEscapedText)
}

// notionMigrationReportWordsEach writes each of names so.
func notionMigrationReportWordsEach(names []string) []string {
	written := make([]string, len(names))
	for index, name := range names {
		written[index] = notionMigrationReportWords(name)
	}
	return written
}

// notionMigrationPlainWords leaves words as they are: what the agent's status
// says of the report's groups.
func notionMigrationPlainWords(words string) string { return words }
