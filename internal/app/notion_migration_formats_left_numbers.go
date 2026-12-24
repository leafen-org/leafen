package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a number shows — a number property's bar or ring and its decimal
// places, and of a formula or a rollup that comes to a number its format too
// — comes with the reading of the person's Notion
// (notion_migration_formats_numbers.go). Each such property whose database
// no reading read, or whose look the run couldn't set, is said among what
// stays at Leafen's defaults (notion_migration_formats_left.go); the person
// can set it in the property's settings too.

// notionMigrationNumberDisplayLeft is the kind of a property whose number
// shows as Leafen's default.
const notionMigrationNumberDisplayLeft = "number_display"

// notionMigrationNumbersRead is what a migration's reading did with the
// numbers: false for each data source it set, by the key the import stages
// it under, true for each property it left, by its own.
type notionMigrationNumbersRead map[string]bool

func (read notionMigrationNumbersRead) add(matched notionMigrationNumbersMatched) {
	for _, source := range matched.Sources {
		read[source] = false
	}
	for _, property := range matched.Left {
		read[property] = true
	}
}

// notionMigrationNumberDisplaysLeft are the properties a run brought over
// that show a number and that the reading didn't set, each by its name in
// its database, in the order the databases and their properties came.
func notionMigrationNumberDisplaysLeft(app core.App, jobID string, read notionMigrationNumbersRead) ([]leafenMCPNotionFormatLeft, error) {
	brought, err := notionMigrationNumberProperties(app, jobID)
	if err != nil {
		return nil, err
	}
	left, sources := []leafenMCPNotionFormatLeft{}, map[string]map[string]notionViewProperty{}
	for _, property := range brought {
		reason := "not_read"
		if _, known := read[property.Source]; known {
			if !read[property.SourceID] {
				continue
			}
			reason = "not_matched"
		}
		known, loaded := sources[property.DataSourceID]
		if !loaded {
			properties, err := notionViewScopeProperties(app, property.DataSourceID, property.PageID)
			if err != nil {
				return nil, err
			}
			known = map[string]notionViewProperty{}
			for _, one := range properties {
				known[one.ID] = one
			}
			sources[property.DataSourceID] = known
		}
		one, live := known[property.PropertyID]
		if !live || !notionMigrationShowsNumber(one) {
			continue
		}
		settings := slices.Clone(notionMigrationFormatSettings[notionMigrationNumberDisplayLeft])
		if one.NativeType != graphValueTypeNumber {
			settings = append(settings, "number_format")
		}
		left = append(left, leafenMCPNotionFormatLeft{
			Kind: notionMigrationNumberDisplayLeft, ID: property.PropertyID, NotionID: property.NotionID, Title: one.Name, Place: property.Database,
			Settings: settings, Reason: reason,
		})
	}
	return left, nil
}

// notionMigrationShowsNumber reports whether a property's cells are numbers:
// a number's, or a formula's or rollup's that comes to one.
func notionMigrationShowsNumber(property notionViewProperty) bool {
	switch property.NativeType {
	case graphValueTypeNumber:
		return true
	case graphValueTypeFormula:
		return notionFormulaResultType(property.FormulaResult) == "number"
	case graphValueTypeRollup:
		return property.RollupResult == "number"
	}
	return false
}
