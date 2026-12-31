package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/reearth/ygo/crdt"
)

// A property a page rule goes by (database_page_rules.go) says so wherever
// the property is read by someone in the workspace: whoever it names in a row
// is given the rule's role on that row's page, so who fills it in gives access
// by it. Its name then shows a key, and says to whom and what. The rule by who
// made a page goes by no property, and marks none.

// propertyGivingAccess is what a property's page rule gives whoever it names,
// and whether it names someone it doesn't yet, the workspace's owner asked
// first (page_rules_put_back.go).
type propertyGivingAccess struct {
	Role  string
	Waits bool
}

// databasePropertiesGivingAccess are the data sources' properties a page rule
// goes by, each with what it gives.
func databasePropertiesGivingAccess(app core.App, dataSourceIDs []string) (map[string]map[string]propertyGivingAccess, error) {
	gives := map[string]map[string]propertyGivingAccess{}
	if len(dataSourceIDs) == 0 {
		return gives, nil
	}
	encoded, err := json.Marshal(dataSourceIDs)
	if err != nil {
		return nil, err
	}
	rules := []storedDatabasePageRule{}
	if err := app.DB().NewQuery(`
		SELECT [[data_source_id]],[[property_id]],[[role]] FROM {{leafen_database_page_rules}}
		WHERE [[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rules); err != nil {
		return nil, err
	}
	if len(rules) == 0 {
		return gives, nil
	}
	waits, err := databasePropertiesNamingWhoWaits(app, string(encoded))
	if err != nil {
		return nil, err
	}
	for _, rule := range rules {
		if gives[rule.DataSourceID] == nil {
			gives[rule.DataSourceID] = map[string]propertyGivingAccess{}
		}
		gives[rule.DataSourceID][rule.PropertyID] = propertyGivingAccess{Role: rule.Role, Waits: waits[rule.DataSourceID][rule.PropertyID]}
	}
	return gives, nil
}

// markPropertiesGivingAccess tells a read of a database's properties which of
// them give access, and what ("givesAccess", "givesAccessWaits").
func markPropertiesGivingAccess(app core.App, items []graphReadItem) error {
	sources := []string{}
	for _, item := range items {
		if item.Kind != graphReadKindProperty {
			continue
		}
		if source, _ := item.Value["dataSourceId"].(string); source != "" && !containsString(sources, source) {
			sources = append(sources, source)
		}
	}
	gives, err := databasePropertiesGivingAccess(app, sources)
	if err != nil || len(gives) == 0 {
		return err
	}
	for _, item := range items {
		if item.Kind != graphReadKindProperty {
			continue
		}
		source, _ := item.Value["dataSourceId"].(string)
		id, _ := item.Value["id"].(string)
		if given := gives[source][id]; given.Role != "" {
			item.Value["givesAccess"] = given.Role
			if given.Waits {
				item.Value["givesAccessWaits"] = true
			}
		}
	}
	return nil
}

// recordDatabasePageRulesChange has the page holding the data source, and the
// pages showing it, read it again after one of its rules changed, as they take
// up another person's change: its properties' keys follow.
func recordDatabasePageRulesChange(app core.App, dataSourceID string) error {
	source := struct {
		Owner  string `db:"owner"`
		PageID string `db:"page_id"`
	}{}
	if found, err := queryOne(app.DB().NewQuery(`SELECT [[owner]], [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": dataSourceID}), &source); err != nil || !found {
		return err
	}
	return recordServerGraphChange(app, source.Owner, source.PageID, "database-page-rules:"+security.RandomString(20),
		crdt.EncodeStateAsUpdateV1(crdt.New(), nil), graphMutationCounts{})
}
