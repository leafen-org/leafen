package app

import (
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a public address shows of a database's properties under their access
// rules (database_property_access.go): what they show anyone, and through a
// view link only what they show its maker too. A view link shows its page as
// its maker may read it (view_links.go), never more than anyone is shown.

// redactPublicGraphItems applies the rules of the read's databases to a
// public read's items. A view link's are read as its maker first, whose
// person-property exceptions read the rows' values, then as anyone is shown
// them; what either hides is named where its column shows.
func redactPublicGraphItems(
	app core.App, authorization publicVisibilityAuthorization, pageID string, items []graphReadItem,
) ([]graphReadItem, error) {
	if authorization.ViewerID == "" {
		return redactGraphItemsForReader(app, "", pageID, items)
	}
	made, err := redactGraphItemsForReader(app, authorization.ViewerID, pageID, items)
	if err != nil {
		return nil, err
	}
	// What the maker isn't shown, by row: their hidden values and what they are left empty of.
	unshown := map[string]map[string][]string{"hiddenValues": {}, "emptyValues": {}}
	columns := []string{}
	for _, item := range made {
		id, _ := item.Value["id"].(string)
		switch item.Kind {
		case graphReadKindProperty:
			columns = append(columns, id)
		case graphReadKindRow:
			for key, rows := range unshown {
				if ids, _ := item.Value[key].([]string); len(ids) > 0 {
					rows[id] = ids
				}
			}
		}
		// The maker's marks of what they may change aren't the visitor's.
		for _, key := range []string{"access", "hiddenValues", "emptyValues", "readOnlyValues", "readOnlyForMe"} {
			delete(item.Value, key)
		}
	}
	shown, err := redactGraphItemsForReader(app, "", pageID, made)
	if err != nil {
		return nil, err
	}
	left := map[string]bool{}
	for _, id := range columns {
		left[id] = true
	}
	for _, item := range shown {
		if id, _ := item.Value["id"].(string); item.Kind == graphReadKindProperty {
			delete(left, id)
		}
	}
	for _, item := range shown {
		id, _ := item.Value["id"].(string)
		if item.Kind != graphReadKindRow {
			continue
		}
		for key, rows := range unshown {
			if len(rows[id]) == 0 {
				continue
			}
			named, _ := item.Value[key].([]string)
			for _, property := range rows[id] {
				if !left[property] && !slices.Contains(named, property) {
					named = append(named, property)
				}
			}
			sort.Strings(named)
			item.Value[key] = named
		}
	}
	return shown, nil
}

// publicPropertyShown reports whether a public address shows a property's
// value in a database page: one out of the trash that its rules show anyone
// and, through a view link, its maker there.
func publicPropertyShown(
	app core.App, authorization publicVisibilityAuthorization, sourceID, rowID, propertyID string,
) (bool, error) {
	shown, err := propertyShownAnyone(app, sourceID, rowID, propertyID)
	if err != nil || !shown || authorization.ViewerID == "" {
		return shown, err
	}
	reader, err := newDatabasePropertyAccessReaderOfRows(app, authorization.ViewerID, []string{sourceID}, []string{rowID})
	if err != nil || reader == nil || !reader.restricted(sourceID, propertyID) {
		return err == nil, err
	}
	row, err := storedPropertyAccessRow(app, rowID)
	if err != nil {
		return false, err
	}
	level, err := reader.level(sourceID, propertyID, row)
	return err == nil && propertyAccessShowsValues(level), err
}

// storedPropertyAccessRow is what a rule reads of a stored database page: who
// made it, as its "Created by" reads (database_row_kept_authors.go), and the
// people its person values name.
func storedPropertyAccessRow(app core.App, rowID string) (*databasePropertyAccessRow, error) {
	createdBy := ""
	if _, err := queryRow(app.DB().NewQuery(`SELECT `+keptCreatedBySQL("[[row_record]].[[id]]", "[[row_record]]")+`
		FROM {{leafen_pages}} [[row_record]] WHERE [[row_record]].[[id]] = {:id}`).
		Bind(dbx.Params{"id": rowID}), &createdBy); err != nil {
		return nil, err
	}
	cells := []storedPropertyAccessCell{}
	if err := app.DB().NewQuery(`
		SELECT [[property_id]], [[value]] FROM {{leafen_database_row_values}} WHERE [[row_id]] = {:rowId}
	`).Bind(dbx.Params{"rowId": rowID}).All(&cells); err != nil {
		return nil, err
	}
	values := make(map[string]string, len(cells))
	for _, cell := range cells {
		values[cell.PropertyID] = cell.Value
	}
	return &databasePropertyAccessRow{ID: rowID, CreatedBy: createdBy, People: func(propertyID string) []string {
		return peopleInValue([]byte(values[propertyID]))
	}}, nil
}
