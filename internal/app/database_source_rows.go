package app

// A data source's rows, their values and its own views sit on its database's
// page under the page's owner: they are read, moved and deleted by that owner
// and page, and every index of their tables begins with the owner or the
// page. A statement that finds them by the source or the property alone reads
// every one of every database — while a change is written, with every other
// change waiting — so it names the owner and the page too.

// databaseSourceRowsSQL narrows row, an alias of leafen_database_rows, to the
// rows of the data source whose id the SQL expression source gives, read
// from the row indexes by the source's owner and page.
func databaseSourceRowsSQL(row, source string) string {
	return row + `.[[owner]] = (SELECT [[owner]] FROM {{leafen_data_sources}} WHERE [[id]] = ` + source + `)
		AND ` + row + `.[[page_id]] = (SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = ` + source + `)
		AND ` + row + `.[[data_source_id]] = ` + source
}

// databasePropertyValuesSQL narrows cell, an alias of
// leafen_database_row_values, to the values of the property whose id the SQL
// expression property gives, by the property's owner and page.
func databasePropertyValuesSQL(cell, property string) string {
	return cell + `.[[owner]] = (SELECT [[owner]] FROM {{leafen_database_properties}} WHERE [[id]] = ` + property + `)
		AND ` + cell + `.[[page_id]] = (SELECT [[page_id]] FROM {{leafen_database_properties}} WHERE [[id]] = ` + property + `)
		AND ` + cell + `.[[property_id]] = ` + property
}

// databaseSourceRowsReadSQL is databaseSourceRowsSQL for a read, which takes
// the rows of a database held apart from both of its pages (undo_hold_apart.go).
func databaseSourceRowsReadSQL(row, source string) string {
	return row + `.[[owner]] = (SELECT [[owner]] FROM {{leafen_data_sources}} WHERE [[id]] = ` + source + `)
		AND ` + row + `.[[page_id]] IN (SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = ` + source + `
			UNION ` + heldDatabaseBothPagesSQL(source) + `)
		AND ` + row + `.[[data_source_id]] = ` + source
}
