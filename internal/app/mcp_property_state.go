package app

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpPropertyState is a property as a data source's configurable state
// gives it, as fetch and the version tools read it, and whether SQL can
// query it.
func mcpPropertyState(
	app core.App, sourceID string, property notionMCPDataSourceProperty,
	byID map[string]notionMCPDataSourceProperty, mcpID func(string) string,
) (map[string]any, bool, error) {
	queryable := true
	description, _ := property.Config["description"].(string)
	entry := map[string]any{
		"description": description, "name": property.Name, "type": mcpNotionPropertyType(property.Type),
	}
	switch property.Type {
	case graphValueTypeNumber:
		// Its format, as Notion's MCP names it — only one chosen
		// ("number_format":"dollar", "number" when picked; none for a bare
		// number, seen 2026-11-14) — so an agent copying a database keeps
		// it (2026-11-13: it couldn't read it). A unique ID's prefix stays
		// unsaid there, as in Notion's ("type":"auto_increment_id" alone).
		if format, chosen := notionChosenNumberFormat(property.Config); chosen {
			entry["number_format"] = format
		}
	case graphValueTypeSelect, graphValueTypeMultiSelect:
		options := []any{}
		for _, option := range mcpPropertyOptions(property.Config) {
			options = append(options, mcpOptionState(sourceID, mcpID(property.ID), option))
		}
		entry["options"] = options
	case graphValueTypeStatus:
		// Its default by name, as Notion's (seen 2026-11-14:
		// "defaultOption":"대기"); no key for a status with no default.
		if name, found := mcpStatusDefaultName(property); found {
			entry["defaultOption"] = name
		}
		entry["groups"] = mcpStatusGroupsState(sourceID, mcpID(property.ID), property)
	case graphValueTypeFormula:
		mcpComputedNumberFormat(entry, property)
		entry["codeUrl"] = fmt.Sprintf("formulaCode://%s/%s", sourceID, mcpID(property.ID))
		queryable = false
	case graphValueTypeRelation:
		target, _ := property.Config["relationDatabaseId"].(string)
		entry["dataSourceUrl"] = mcpDataSourceURL(app, target)
		// A two-way relation names its pair on the target, as Notion's
		// MCP does (seen 2026-11-09: "propertyUrl":
		// "collectionProperty://<target>/R1NBfg"); one that pairs with
		// itself is a one-way relation.
		if pairID, _ := property.Config["relatedPropertyId"].(string); pairID != "" && pairID != property.ID && target != "" {
			targetIDs, err := loadNotionPropertyIDs(app, target)
			if err != nil {
				return nil, false, err
			}
			if public := targetIDs.publicID(pairID); public != "" {
				entry["propertyUrl"] = fmt.Sprintf("collectionProperty://%s/%s", mcpDataSourcePublicID(app, target), notionMCPPropertyID(public))
			}
		}
	case graphValueTypeRollup:
		mcpComputedNumberFormat(entry, property)
		relationID, _ := property.Config["rollupRelationPropertyId"].(string)
		targetID, _ := property.Config["rollupTargetPropertyId"].(string)
		function, _ := property.Config["rollupFunction"].(string)
		target, _ := byID[relationID].Config["relationDatabaseId"].(string)
		entry["aggregation"] = function
		entry["relationPropertyUrl"] = fmt.Sprintf("collectionProperty://%s/%s", sourceID, mcpID(relationID))
		entry["targetPropertyType"] = mcpPropertyTypeOf(app, target, targetID)
		targetIDs, err := loadNotionPropertyIDs(app, target)
		if err != nil {
			return nil, false, err
		}
		entry["targetPropertyUrl"] = fmt.Sprintf("collectionProperty://%s/%s", mcpDataSourcePublicID(app, target), notionMCPPropertyID(targetIDs.publicID(targetID)))
		queryable = false
	case graphValueTypeDate, graphValueTypePlace:
		columns := []any{}
		for _, column := range mcpSQLiteColumns(property) {
			columns = append(columns, map[string]any{"name": column.Name, "sqlType": column.SQLType})
		}
		entry["querySqlColumns"] = map[string]any{
			"columns": columns, "usage": mcpFetchQueryColumnsUsage,
		}
	}
	return entry, queryable, nil
}

// mcpComputedNumberFormat gives a formula's or a rollup's state the number
// format chosen for it, by the name a number's has: its number shows in it
// on the screen, and an agent copying the database, or asked to show a total
// in dollars, reads whether it is set (2026-12-22).
func mcpComputedNumberFormat(entry map[string]any, property notionMCPDataSourceProperty) {
	if format, chosen := notionChosenNumberFormat(property.Config); chosen {
		entry["number_format"] = format
	}
}
