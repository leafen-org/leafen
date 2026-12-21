package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databaseRowTrashTitleSQL is the title of the database page bound as row,
// as its title property stores it (JSON text), for a list of the trash's
// database pages; untitled, an empty one, for a read that names only the
// lines it shows after (readDatabaseRowTrashTitles): the trash's own list
// reads every database page in the trash for each answer and shows a window
// of them.
func databaseRowTrashTitleSQL(row string, titled bool) string {
	if !titled {
		return `''`
	}
	return `COALESCE((
				SELECT [[value]].[[value]] FROM {{leafen_database_row_values}} AS [[value]]
				JOIN {{leafen_database_properties}} AS [[property]]
					ON [[property]].[[id]] = [[value]].[[property_id]] AND [[property]].[[type]] = 'title'
				WHERE [[value]].[[row_id]] = ` + row + ` LIMIT 1
			), '')`
}

// readDatabaseRowTrashTitles reads the titles of some database pages, by
// their IDs, as a list of the trash's database pages names them.
func readDatabaseRowTrashTitles(app core.App, ids []string) (map[string]string, error) {
	titles := map[string]string{}
	if len(ids) == 0 {
		return titles, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	stored := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[shown]].[[value]] AS [[id]], ` + databaseRowTrashTitleSQL("[[shown]].[[value]]", true) + ` AS [[title]]
		FROM json_each({:ids}) AS [[shown]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored); err != nil {
		return nil, err
	}
	for _, row := range stored {
		title := ""
		if row.Title != "" && json.Unmarshal([]byte(row.Title), &title) != nil {
			title = ""
		}
		titles[row.ID] = title
	}
	return titles, nil
}

// databaseRowTrashItemsAsRead names the lines, and the sources they went with,
// as readerID reads the names, all together.
func databaseRowTrashItemsAsRead(app core.App, readerID string, items []databaseRowTrashItem) []databaseRowTrashItem {
	names := newListedNames()
	for index := range items {
		names.page(items[index].RowID, &items[index].Title)
		names.source(items[index].DataSourceID, &items[index].SourceTitle)
	}
	names.asRead(app, readerID)
	return items
}
