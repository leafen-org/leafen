package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	nativeDeletedPropertyValuesSearchVersion  = 1074
	nativeDeletedPropertyValuesSearchChecksum = "47e1ad13d779db83f444af2b9afbbb2dc032dc890a6600ae47788104f9738bad"
)

// requeueSearchDeletedPropertyValues is migration 1074's content: the entries
// of the items of a database that has a property in Deleted properties, had
// one deleted for good or had one's type changed are made again, without the
// values that went, which search kept until each item changed for something
// else (database_property_rows_search.go).
func requeueSearchDeletedPropertyValues(app core.App) error {
	types, err := json.Marshal(databaseRowSearchTypes)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_search_dirty}} ([[page_id]], [[workspace_id]], [[version]], [[enqueued_at]])
		SELECT [[entry]].[[page_id]], [[entry]].[[workspace_id]], 1, {:now} FROM {{leafen_search_pages}} AS [[entry]]
		CROSS JOIN {{leafen_database_row_pages}} AS [[row]] ON [[row]].[[row_id]] = [[entry]].[[page_id]]
		WHERE [[row]].[[data_source_id]] IN (
				SELECT [[property]].[[data_source_id]] FROM {{leafen_database_property_trash}} AS [[trash]]
				CROSS JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[trash]].[[property_id]]
				WHERE [[property]].[[type]] IN (SELECT [[value]] FROM json_each({:types}))
				UNION SELECT [[data_source_id]] FROM {{leafen_database_property_conversions}})
			OR [[row]].[[container_page_id]] IN (
				SELECT [[page_id]] FROM {{leafen_database_mutation_jobs}} WHERE [[target_kind]] = {:property})
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[workspace_id]] = excluded.[[workspace_id]],
			[[version]] = [[leafen_search_dirty]].[[version]] + 1,
			[[enqueued_at]] = excluded.[[enqueued_at]]
	`).Bind(dbx.Params{
		"now": time.Now().UnixMilli(), "types": string(types), "property": databaseMutationTargetProperty,
	}).Execute()
	return err
}

func validateSearchDeletedPropertyValuesRequeued(app core.App) error {
	for _, table := range []string{
		"leafen_search_pages", "leafen_search_dirty", "leafen_database_properties", "leafen_database_property_trash",
		"leafen_database_property_conversions", "leafen_database_mutation_jobs",
	} {
		if !app.HasTable(table) {
			return errors.New("search deleted property values: the table " + table + " is missing")
		}
	}
	return nil
}
