package app

import (
	"encoding/json"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database page holding a value of a property its mover may not edit under
// the property's access rule stays in its database, for another database and
// for a place among the pages alike, whatever access they have to the page. One
// with nothing in such a property moves, and someone with full access to the
// database moves either.

// refuseUneditableValueMoved refuses the move of a row for the value it holds
// in a property.
func refuseUneditableValueMoved(sight *databaseValueSight, rowID, propertyID string) error {
	if edits, err := sight.edits(rowID, propertyID); err != nil || edits {
		return err
	}
	return refusedFor(http.StatusForbidden, errorCodeDatabaseRowPageMoveUneditable, "The page holds a value of a property you can't edit, "+
		"so it can't leave its database: ask someone with full access to the database to move it, or to open the property to you.")
}

// refuseUneditableValuesMoved is refuseUneditableValueMoved for every value a
// row holds.
func refuseUneditableValuesMoved(app core.App, moverID, rowID string) error {
	if ruled, err := anyPropertyAccessRule(app); err != nil || !ruled || moverID == "" {
		return err
	}
	cells := []struct {
		PropertyID string `db:"property_id"`
		Type       string `db:"type"`
		Value      string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].[[property_id]], [[cell]].[[type]], [[cell]].[[value]] FROM {{leafen_database_row_values}} AS [[cell]]
		JOIN {{leafen_database_property_access}} AS [[rule]] ON [[rule]].[[property_id]] = [[cell]].[[property_id]]
		WHERE [[cell]].[[row_id]] = {:rowId} ORDER BY [[cell]].[[property_id]]
	`).Bind(dbx.Params{"rowId": rowID}).All(&cells); err != nil {
		return err
	}
	sight := newDatabaseValueSight(app, moverID)
	for _, cell := range cells {
		if _, uncarried := databaseRowPageMoveUncarriedTypes[cell.Type]; uncarried || databaseRowPageMoveValueEmpty(json.RawMessage(cell.Value)) {
			continue
		}
		if err := refuseUneditableValueMoved(sight, rowID, cell.PropertyID); err != nil {
			return err
		}
	}
	return nil
}
