package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property in Deleted properties keeps its values, for a restore to bring
// back, but no read of a database's rows gives them: not a page's read, not
// a query's rows, not the content graph the app's views, an agent's calls and
// a published page read. Each lists the database's properties without it: a
// property deleted in the app and one taken out through the API both leave
// the page's properties, its database's query and its property item, and both
// wait in Deleted properties. Restoring the property brings its values back to them
// all. The reads used to give them to anyone who read the rows, an agent
// among them, beside a list of properties without theirs. A workspace's
// export keeps them, with the property marked deleted, for a restore of the
// workspace to keep its trash.

// deletedPropertyIDsAmong is which of the properties named are in Deleted
// properties, or are being deleted for good.
func deletedPropertyIDsAmong(app core.App, named map[string]struct{}) (map[string]struct{}, error) {
	if len(named) == 0 {
		return nil, nil
	}
	encoded, err := databaseMutationIDJSON(named)
	if err != nil {
		return nil, err
	}
	deleted := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[property_id]] FROM {{leafen_database_property_trash}}
		WHERE [[property_id]] IN (SELECT [[value]] FROM json_each({:propertyIds}))
	`).Bind(dbx.Params{"propertyIds": encoded}).Column(&deleted); err != nil || len(deleted) == 0 {
		return nil, err
	}
	gone := make(map[string]struct{}, len(deleted))
	for _, propertyID := range deleted {
		gone[propertyID] = struct{}{}
	}
	return gone, nil
}

// withoutDeletedPropertyValues leaves out of rows' stored values those of
// properties in Deleted properties: a database page's read and the content
// graph's rows.
func withoutDeletedPropertyValues(app core.App, stored []storedGraphRowValue) ([]storedGraphRowValue, error) {
	named := make(map[string]struct{}, len(stored))
	for _, value := range stored {
		named[value.PropertyID] = struct{}{}
	}
	gone, err := deletedPropertyIDsAmong(app, named)
	if err != nil || len(gone) == 0 {
		return stored, err
	}
	kept := stored[:0]
	for _, value := range stored {
		if _, isGone := gone[value.PropertyID]; !isGone {
			kept = append(kept, value)
		}
	}
	return kept, nil
}

// withoutDeletedQueryValues leaves out of a query's rows the values of
// properties in Deleted properties, the native query's, its connection's and
// leafen_call's alike. They are left out as the rows are answered, so a
// query's results kept from before a property went or came back answer as
// the property is now.
func withoutDeletedQueryValues(app core.App, rows []databaseQueryRow) error {
	named := map[string]struct{}{}
	for _, row := range rows {
		for propertyID := range row.Values {
			named[propertyID] = struct{}{}
		}
		for propertyID := range row.Computed {
			named[propertyID] = struct{}{}
		}
	}
	gone, err := deletedPropertyIDsAmong(app, named)
	if err != nil || len(gone) == 0 {
		return err
	}
	for index := range rows {
		for propertyID := range gone {
			delete(rows[index].Values, propertyID)
			delete(rows[index].Computed, propertyID)
		}
	}
	return nil
}
