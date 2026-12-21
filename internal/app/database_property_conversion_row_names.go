package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePropertyConversionNamedRows are, of a data source's rows out of
// trash, those of the ids asked that are among them, and for each title
// asked the first of them in their order whose title it is.
type databasePropertyConversionNamedRows struct {
	held   map[string]bool
	titled map[string]string
}

// databasePropertyConversionRowsNamed finds a data source's rows by id and by
// title, each by its index: the rows a turn of a conversion to a relation
// names, which it asks for alone (databasePropertyConversion.RelationFrom).
func databasePropertyConversionRowsNamed(
	app core.App, dataSourceID string, ids, titles []string,
) (databasePropertyConversionNamedRows, error) {
	named := databasePropertyConversionNamedRows{held: map[string]bool{}, titled: map[string]string{}}
	// A row is found by its id alone, then read as the data source's out of
	// trash (the unary + keeps the data source's indexes from finding it,
	// which went through every row of it).
	ofSource := `+[[row]].[[owner]] = (SELECT [[owner]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
		AND +[[row]].[[page_id]] = (SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
		AND +[[row]].[[data_source_id]] = {:source}
		AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} AS [[trash]] WHERE [[trash]].[[row_id]] = [[row]].[[id]])`
	if len(ids) > 0 {
		encoded, err := json.Marshal(ids)
		if err != nil {
			return named, err
		}
		held := []string{}
		if err := app.DB().NewQuery(`SELECT [[row]].[[id]] FROM json_each({:ids}) AS [[asked]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[asked]].[[value]]
			WHERE ` + ofSource,
		).Bind(dbx.Params{"ids": string(encoded), "source": dataSourceID}).Column(&held); err != nil {
			return named, err
		}
		for _, id := range held {
			named.held[id] = true
		}
	}
	if len(titles) == 0 {
		return named, nil
	}
	encoded, err := json.Marshal(titles)
	if err != nil {
		return named, err
	}
	// The titles stored as text are found by their words; one stored
	// otherwise, which the index holds as none, is read here.
	words := databaseRowTitleWordsSQL("[[title]].[[value]]")
	// The titles are read first, by their index, then their rows.
	found := func(match string) string {
		return `SELECT [[row]].[[id]] AS [[id]], [[title]].[[value]] AS [[title]], [[row]].[[position]] AS [[position]]
			FROM {{leafen_database_row_values}} AS [[title]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[title]].[[row_id]]
			WHERE [[title]].[[owner]] = (SELECT [[owner]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
				AND [[title]].[[page_id]] = (SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:source})
				AND [[title]].[[type]] = '` + graphValueTypeTitle + `' AND ` + match + ` AND ` + ofSource
	}
	rows := []struct {
		ID       string `db:"id"`
		Title    string `db:"title"`
		Position string `db:"position"`
	}{}
	if err := app.DB().NewQuery(found(words+` IN (SELECT [[value]] FROM json_each({:titles}))`) + `
		UNION ALL ` + found(words+` IS NULL`) + `
		ORDER BY [[position]], [[id]]`,
	).Bind(dbx.Params{"source": dataSourceID, "titles": string(encoded)}).All(&rows); err != nil {
		return named, err
	}
	asked := make(map[string]bool, len(titles))
	for _, title := range titles {
		asked[title] = true
	}
	for _, row := range rows {
		title := databaseRowTitleText(row.Title)
		if _, taken := named.titled[title]; asked[title] && !taken {
			named.titled[title] = row.ID
		}
	}
	return named, nil
}
