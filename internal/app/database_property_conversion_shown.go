package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property whose type changed converts its cells after the change, a turn
// of them at a time (database_property_conversion.go), and until its turn a
// cell keeps the value and the type it was written as. A screen reading the
// property meanwhile read such a cell by the property's new type: a text
// column made of a relation showed the related rows' IDs, "r0…19998,r0…",
// until their turn came, on the database's page and in a view linked to it.
// While its property's conversion goes on, a cell of a type the property no
// longer stores its values as reads as empty, as the screen that made the
// change shows it (propertyTypeChangeRows.ts), and as converted once its
// turn has come.

// graphRowValuesShown are rows' stored cells as a person's screen reads them
// — a page's graph, a row's page and the rows it relates to: relations
// without the rows in trash or moved to another database, no values of the
// properties in Deleted properties, and none of a property's its conversion
// hasn't reached yet.
func graphRowValuesShown(app core.App, stored []storedGraphRowValue) ([]storedGraphRowValue, error) {
	if err := hideTrashedRelationTargets(app, stored); err != nil {
		return nil, err
	}
	stored, err := withoutDeletedPropertyValues(app, stored)
	if err != nil {
		return nil, err
	}
	return withoutValuesAwaitingConversion(app, stored)
}

// withoutValuesAwaitingConversion leaves out the cells of a property being
// converted that are of a type it no longer stores its values as.
func withoutValuesAwaitingConversion(app core.App, stored []storedGraphRowValue) ([]storedGraphRowValue, error) {
	named := make(map[string]struct{}, len(stored))
	for _, value := range stored {
		named[value.PropertyID] = struct{}{}
	}
	if len(named) == 0 {
		return stored, nil
	}
	encoded, err := databaseMutationIDJSON(named)
	if err != nil {
		return nil, err
	}
	converting := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[property]].[[id]], [[property]].[[type]]
		FROM {{leafen_database_property_conversions}} AS [[conversion]]
		JOIN {{leafen_database_properties}} AS [[property]] ON [[property]].[[id]] = [[conversion]].[[property_id]]
		WHERE [[conversion]].[[property_id]] IN (SELECT [[value]] FROM json_each({:propertyIds}))
			AND [[conversion]].[[status]] = {:pending}
	`).Bind(dbx.Params{"propertyIds": encoded, "pending": databasePropertyConversionPending}).All(&converting); err != nil || len(converting) == 0 {
		return stored, err
	}
	types := make(map[string]string, len(converting))
	for _, property := range converting {
		types[property.ID] = property.Type
	}
	kept := stored[:0]
	for _, value := range stored {
		if to, converting := types[value.PropertyID]; converting && !graphValueTypesShareRepresentation(value.Type, to) {
			continue
		}
		kept = append(kept, value)
	}
	return kept, nil
}
