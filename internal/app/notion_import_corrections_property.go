package app

import (
	"encoding/json"
	"maps"

	"ganigeorgiev.com/pocketbase/dbx"
)

// propertyMadeBefore says whether a staged relation or rollup is a property
// already, corrected if an earlier run made it.
func (linker *notionImportLinker) propertyMadeBefore(source storedNotionSource, plan notionDatabasePropertyPlan) (bool, error) {
	existing, err := linker.propertyID(source.SourceID)
	if err != nil || existing == "" {
		return false, err
	}
	return true, linker.correctProperty(source, plan, existing)
}

// correctProperty gives a relation or a rollup an earlier run made what
// conversions since that run's bring besides (notion_import_corrections.go):
// a relation held to one page is held to one, unless a row relates to more
// now, and a rollup per status group counts its group. One a person changed
// in Leafen since — another type, another related database, another function
// — stays as it is, and so does one that stands for another column.
func (linker *notionImportLinker) correctProperty(source storedNotionSource, plan notionDatabasePropertyPlan, propertyID string) error {
	earlier, corrects, err := linker.earlierConversion()
	if err != nil || !corrects || earlier >= 1 || plan.Link == nil {
		return err
	}
	if aliased, err := linker.aliased(source.SourceID); err != nil || aliased {
		return err
	}
	pageIDs := []string{}
	if err := linker.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": propertyID}).Column(&pageIDs); err != nil || len(pageIDs) != 1 {
		return err
	}
	property, found, err := loadDatabasePropertyRecord(linker.app, pageIDs[0], propertyID)
	if err != nil || !found || property.Type != plan.Type {
		return err
	}
	config := maps.Clone(property.Config)
	if config == nil {
		return nil
	}
	switch plan.Type {
	case graphValueTypeRelation:
		if databaseRelationLimit(plan.Config) != 1 || databaseRelationLimit(config) == 1 {
			return nil
		}
		target, err := linker.relationTarget(*plan.Link)
		if err != nil || target == "" || config["relationDatabaseId"] != target {
			return err
		}
		var several int
		if err := linker.app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_database_row_values}} AS [[cell]]
			WHERE ` + databasePropertyValuesSQL("[[cell]]", "{:id}") + `
				AND json_valid([[value]]) AND json_type([[value]])='array' AND json_array_length([[value]])>1)`).
			Bind(dbx.Params{"id": propertyID}).Row(&several); err != nil || several != 0 {
			return err
		}
		config["limit"] = 1
	case graphValueTypeRollup:
		now := maps.Clone(plan.Config)
		if done, err := linker.rollupConfig(now, source.SourceID, *plan.Link, func() error { return nil }); done || err != nil {
			return err
		}
		for _, setting := range []string{"rollupFunction", "rollupRelationPropertyId", "rollupTargetPropertyId"} {
			if config[setting] != now[setting] {
				return nil
			}
		}
		if given, _ := config["rollupStatusGroup"].(string); given != "" || now["rollupStatusGroup"] == nil {
			return nil
		}
		config["rollupStatusGroup"] = now["rollupStatusGroup"]
	default:
		return nil
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return err
	}
	taken, err := linker.saveCorrected(pageIDs[0], graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
		ID: propertyID, DataSourceID: property.DataSourceID, Type: property.Type, Name: property.Name,
		Position: property.Position, Config: encoded,
	}})
	if taken {
		linker.corrected++
	}
	return err
}
