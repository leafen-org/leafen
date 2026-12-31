package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A formula that read a database through a relation goes on naming the
// properties there once the relation leads to another database, holds another
// type of value or is deleted for good, and what they are called is no more
// for everyone to read than it was before (settings_closed_tables.go). So a
// property keeps the databases it led to as a relation, and a database's title,
// which is never deleted, those of the relations deleted from it. What their
// formulas and buttons may name goes on being looked for there too
// (settingsSight.reachedTables).

const databaseRelationFormerTargetsKey = "formerRelationDatabaseIds"

func databaseRelationFormerTargets(config map[string]any) []string {
	values, _ := config[databaseRelationFormerTargetsKey].([]any)
	targets := make([]string, 0, len(values))
	for _, value := range values {
		if target, ok := value.(string); ok && target != "" && !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	return targets
}

// databaseRelationTargetsLed are the databases a property's settings lead to
// and led to, but for now, which they lead to anyway.
func databaseRelationTargetsLed(propertyType string, config map[string]any, now string) []string {
	targets := databaseRelationFormerTargets(config)
	if target := mapString(config, "relationDatabaseId"); propertyType == graphValueTypeRelation && target != "" && !slices.Contains(targets, target) {
		targets = append(targets, target)
	}
	return slices.DeleteFunc(targets, func(target string) bool { return target == now })
}

// recordDatabaseRelationFormerTargets keeps, on each property the operations
// write, the databases it led to: those its settings say so far, whatever the
// change says of them, and the one it leads to no more.
func recordDatabaseRelationFormerTargets(current map[string]databasePropertyAuthority, operations []graphOperation) error {
	for index, operation := range operations {
		property := operation.Property
		if operation.Kind != graphOperationKindUpsertProperty || property == nil {
			continue
		}
		entity, exists := current[property.ID]
		if !exists {
			continue
		}
		config := map[string]any{}
		if err := json.Unmarshal(property.Config, &config); err != nil {
			return err
		}
		now := ""
		if property.Type == graphValueTypeRelation {
			now = mapString(config, "relationDatabaseId")
		}
		led := databaseRelationTargetsLed(entity.Type, entity.Config, now)
		if slices.Equal(led, databaseRelationFormerTargets(config)) {
			continue
		}
		config[databaseRelationFormerTargetsKey] = led
		if len(led) == 0 {
			delete(config, databaseRelationFormerTargetsKey)
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		rewritten := *property
		rewritten.Config = encoded
		operations[index].Property = &rewritten
	}
	return nil
}

// keepDeletedRelationTargets keeps on its database's title what a property
// about to be deleted for good led to.
func keepDeletedRelationTargets(app core.App, owner, pageID, propertyID string) error {
	property := struct {
		DataSourceID string `db:"data_source_id"`
		Type         string `db:"type"`
		Config       string `db:"config"`
	}{}
	if found, err := queryOne(app.DB().NewQuery(`
		SELECT [[data_source_id]], [[type]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[id]] = {:id}
	`).Bind(dbx.Params{"owner": owner, "pageId": pageID, "id": propertyID}), &property); err != nil || !found {
		return err
	}
	config := map[string]any{}
	if json.Unmarshal([]byte(property.Config), &config) != nil {
		return nil
	}
	led := databaseRelationTargetsLed(property.Type, config, property.DataSourceID)
	if len(led) == 0 {
		return nil
	}
	titleID, title := "", ""
	if found, err := queryRow(app.DB().NewQuery(`
		SELECT [[id]], [[config]] FROM {{leafen_database_properties}}
		WHERE [[data_source_id]] = {:source} AND [[type]] = {:title} ORDER BY [[position]], [[id]] LIMIT 1
	`).Bind(dbx.Params{"source": property.DataSourceID, "title": graphValueTypeTitle}), &titleID, &title); err != nil || !found {
		return err
	}
	kept := map[string]any{}
	if json.Unmarshal([]byte(title), &kept) != nil {
		return nil
	}
	targets := databaseRelationFormerTargets(kept)
	for _, target := range led {
		if !slices.Contains(targets, target) {
			targets = append(targets, target)
		}
	}
	kept[databaseRelationFormerTargetsKey] = targets
	encoded, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_database_properties}} SET [[config]] = {:config} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": titleID, "config": string(encoded)}).Execute()
	return err
}
