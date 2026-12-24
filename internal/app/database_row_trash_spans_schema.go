package app

// A row brought back from trash keeps the time it spent there: a page version
// taken while it was in trash shows it away, marks its return as a change and
// takes it away again when restored. The trash
// marker itself goes when the row comes back, so each stay ends here as a
// span from its trash time to its restore time.

// databaseRowStayNamedSQL holds for a stay in the trash of one of the rows
// {:list} names or of a row that went and came back with one.
func databaseRowStayNamedSQL(list string) string {
	return `EXISTS (SELECT 1 FROM json_each({:` + list + `}) AS [[named]]
		CROSS JOIN {{leafen_database_row_trash_spans}} AS [[along]] ON [[along]].[[row_id]] = [[named]].[[value]]
		WHERE [[along]].[[trashed_at]] = [[stay]].[[trashed_at]] AND [[along]].[[restored_at]] = [[stay]].[[restored_at]])`
}

// databaseRowAwayAtSQL holds for a row that was in trash at {:at} and has come
// back since, by the times and by what the page's changes say against them
// (pageHistoryRowsThen).
func databaseRowAwayAtSQL(rowColumn string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_database_row_trash_spans}} AS [[stay]]
		WHERE [[stay]].[[row_id]] = ` + rowColumn + ` AND [[stay]].[[restored_at]] > {:at} AND CASE WHEN [[stay]].[[trashed_at]] <= {:at}
			THEN NOT ` + databaseRowStayNamedSQL("backThen") + ` ELSE ` + databaseRowStayNamedSQL("goneThen") + ` END)`
}

// databaseRowBackByAtSQL holds for a row that had come back from trash by
// {:at}: a row a version shows that the one before it didn't, back from
// trash rather than new.
func databaseRowBackByAtSQL(rowColumn string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_database_row_trash_spans}} AS [[stay]]
		WHERE [[stay]].[[row_id]] = ` + rowColumn + ` AND ([[stay]].[[restored_at]] <= {:at} OR ` + databaseRowStayNamedSQL("backThen") + `))`
}
