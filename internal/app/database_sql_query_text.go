package app

// A SQL query compares text composed (NFC), the snapshot's values, the
// query's strings and its parameters alike, so text kept decomposed (NFD,
// as a file name a Mac wrote) matches as it reads: "광동이샹" kept as its
// letters' parts is found by =, IN and LIKE as typed (2026-11-16: an import
// left such titles, which = and IN missed and only part of a LIKE found), and
// so does a character kept as it came that another stands for (comparedText).
// Results give a value as it is kept (database_sql_query_kept_values.go).
func databaseSQLComposed(value any) any {
	switch typed := value.(type) {
	case string:
		return comparedText(typed)
	case []any:
		composed := make([]any, len(typed))
		for index, item := range typed {
			composed[index] = databaseSQLComposed(item)
		}
		return composed
	case []string:
		composed := make([]string, len(typed))
		for index, item := range typed {
			composed[index] = comparedText(item)
		}
		return composed
	case map[string]any:
		composed := make(map[string]any, len(typed))
		for key, item := range typed {
			composed[key] = databaseSQLComposed(item)
		}
		return composed
	}
	return value
}

// A title's or text's value in SQL is its words ("a <mention>page</mention>
// 끝" reads "a  끝", a link its words alone, formatting left out), while
// words are all it holds
// that an agent needs; one holding a mention, a link or an equation reads
// as the Markdown fetch and rows mode give it (mcpTextCellMarkdown) — its
// words, and each mention, link, equation and mark as fetch writes them —
// so an agent sees what it names and, writing it back as it read it, keeps
// it (an agent tidying some 200 rows read the
// mentions in its memos as blanks, and lost the links of the memos it wrote
// back from SQL). A query compares the value as it gives it.

// databaseSQLTextValue is a title's or text's value as SQL reads it: words,
// its words (mcpSQLTextWords), or its Markdown.
func databaseSQLTextValue(property storedNotionDatabaseRowPageProperty, words any, mentions notionMarkdownMentions) any {
	if !databaseSQLTextHoldsMore(databaseStoredSpans(property.Spans.String)) {
		return words
	}
	if markdown, written := mcpTextCellMarkdown(property, mentions); written {
		return markdown
	}
	return words
}

// databaseSQLPartValue is a part of a property's value as the SQL rows give
// it, from what fetch reads (mcpDatabasePropertyParts): a text by its
// mentions' names, where they are given, a time in SQL's form, and who made
// or edited the page as SQL names them (notionPersonSQLPrefix).
func databaseSQLPartValue(
	authority mcpAuthority, property storedNotionDatabaseRowPageProperty, value any, named ...notionMarkdownMentions,
) any {
	switch normalizeNotionDatabaseRowPagePropertyType(property.Type) {
	case graphValueTypeTitle, graphValueTypeRichText:
		if len(named) > 0 {
			return databaseSQLTextValue(property, value, named[0])
		}
	case graphValueTypeDate, graphValueTypeCreatedTime, graphValueTypeLastEditedTime:
		return databaseSQLTimeText(value, authority.clock())
	case graphValueTypeCreatedBy, graphValueTypeLastEditedBy:
		if address, isText := value.(string); isText {
			return notionPersonSQLPrefix + notionPersonReferenceID(address)
		}
	}
	return value
}

// databaseSQLTextHoldsMore says spans hold what words alone lose: a
// mention, a link or an equation.
func databaseSQLTextHoldsMore(spans []graphTextSpan) bool {
	for _, span := range spans {
		if span.Mention != "" || span.Link != "" || span.Equation != "" {
			return true
		}
	}
	return false
}
