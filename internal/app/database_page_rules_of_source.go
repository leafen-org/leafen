package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePageRulesKey is a data source's page rules, as a content change
// keeps them for its length (write_lookup_memo.go): a paste into a thousand
// rows asked them a thousand times while it held the write connection.
type databasePageRulesKey struct{ sourceID string }

// loadDatabasePageRulesOfSource reads a data source's page rules, the widest
// role first, then in the order they were made.
func loadDatabasePageRulesOfSource(app core.App, sourceID string) ([]storedDatabasePageRule, error) {
	return writeLookup(app, databasePageRulesKey{sourceID}, func() ([]storedDatabasePageRule, error) {
		rules := []storedDatabasePageRule{}
		err := app.DB().NewQuery(`
			SELECT [[id]],[[owner]],[[page_id]],[[data_source_id]],[[property_id]],[[role]],[[created_by]]
			FROM {{leafen_database_page_rules}} WHERE [[data_source_id]]={:sourceId}
			ORDER BY CASE [[role]] WHEN 'edit' THEN 0 WHEN 'comment' THEN 1 ELSE 2 END,[[created_at]],[[id]]
		`).Bind(dbx.Params{"sourceId": sourceID}).All(&rules)
		return rules, err
	})
}

// forgetDatabasePageRulesOfSources drops the page rules a content change
// kept, after it took a rule away (a property gone or no longer naming
// people takes its rules with it).
func forgetDatabasePageRulesOfSources(app core.App) {
	forgetWriteLookups(app, func(key any) bool {
		_, rules := key.(databasePageRulesKey)
		return rules
	})
}
