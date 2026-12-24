package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
)

// A property turned into objects links each row's names to the rows of the
// data source they go to by title (objectRow). The source's rows are read by
// their titles, by the source's owner and page as the row indexes begin, and
// each name is then looked up among them: read again for each name, every
// name of every row read the whole row table. They are read once a move,
// not once a link window: what a window read and made is kept for the next
// (notion_migration_object_titles_kept.go) while nothing else in the
// workspace has changed since, else read again — read once a window, a
// 30,000-row source was read whole for each of the move's ~940 windows,
// inside the write each takes.

// notionObjectTitles are the rows of a data source by their trimmed titles,
// with each row's title, as the link window reads and makes them, each title
// as it reads (comparedText): a row an earlier run made may spell a character
// otherwise than Notion gives it now.
type notionObjectTitles struct {
	rows    map[string][]string
	titleOf map[string]string
}

// made keeps a row objectRow made, or wrote again, with the title name.
func (titles *notionObjectTitles) made(rowID, name string) {
	name = comparedText(name)
	if was, known := titles.titleOf[rowID]; known {
		kept := titles.rows[was][:0]
		for _, id := range titles.rows[was] {
			if id != rowID {
				kept = append(kept, id)
			}
		}
		titles.rows[was] = kept
	}
	titles.titleOf[rowID] = name
	titles.rows[name] = append(titles.rows[name], rowID)
}

// objectRowsByTitle are a data source's rows out of the trash by their
// titles, read once a window, and its title property.
func (linker *notionImportLinker) objectRowsByTitle(dataSourceID string) (*notionObjectTitles, string, error) {
	var title string
	if err := linker.app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_properties}} WHERE [[data_source_id]]={:dataSourceId} AND [[type]]='title' LIMIT 1
	`).Bind(dbx.Params{"dataSourceId": dataSourceID}).Row(&title); err != nil {
		return nil, "", err
	}
	if known, read := linker.objectRows[dataSourceID]; read {
		return known, title, nil
	}
	if kept, err := linker.keptObjectTitles(dataSourceID); err != nil || kept != nil {
		return kept, title, err
	}
	rows := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[id]], trim(json_extract([[value]].[[value]], '$')) AS [[title]]
		FROM {{leafen_database_rows}} AS [[row]]
		CROSS JOIN {{leafen_database_row_values}} AS [[value]] ON [[value]].[[row_id]] = [[row]].[[id]] AND [[value]].[[property_id]] = {:title}
		WHERE ` + databaseSourceRowsSQL("[[row]]", "{:dataSourceId}") + ` AND json_valid([[value]].[[value]])
			AND trim(json_extract([[value]].[[value]], '$')) IS NOT NULL AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
	`).Bind(dbx.Params{"dataSourceId": dataSourceID, "title": title}).All(&rows); err != nil {
		return nil, "", err
	}
	titles := &notionObjectTitles{rows: map[string][]string{}, titleOf: make(map[string]string, len(rows))}
	for _, row := range rows {
		title := comparedText(row.Title)
		titles.titleOf[row.ID] = title
		titles.rows[title] = append(titles.rows[title], row.ID)
	}
	if linker.objectRows == nil {
		linker.objectRows = map[string]*notionObjectTitles{}
	}
	linker.objectRows[dataSourceID] = titles
	return titles, title, nil
}
