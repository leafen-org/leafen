package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// fillPageHistoryComputedValues gives a database page's version, and the
// rows of a version's databases, their formulas' and rollups' values as its
// reader's screen works them out: from the version's own values, the related
// pages they name read as they are now — a rollup summing the version's
// related rows' quantities as they were changed after it, a formula adding
// that sum to the version's stock, in a page's version preview and its
// restore preview alike, less the related rows in the trash now. A version
// keeps no such value, and its preview showed the rollup empty and the
// formula worked out over an empty rollup.
// Values the reader may not see are left out before, so no formula reads them.
func fillPageHistoryComputedValues(app core.App, readerID, pageID string, response *pageHistorySnapshotResponse) error {
	if len(response.Values) > 0 {
		if err := fillPageHistoryRowsComputedValues(app, readerID, nil, []pageHistoryDatabaseRowWire{
			{ID: pageID, Values: response.Values},
		}); err != nil {
			return err
		}
	}
	for _, database := range response.databaseTables() {
		if err := fillPageHistoryRowsComputedValues(app, readerID, database.Properties, database.Rows); err != nil {
			return err
		}
	}
	return nil
}

// fillPageHistoryRowsComputedValues works out the computed values of rows of
// one database, read together: a page's own values (shown, nil: all its
// database's), or a version's table, whose properties then say which it
// shows as computed.
func fillPageHistoryRowsComputedValues(
	app core.App, readerID string, shown []pageHistoryDatabasePropertyWire, rows []pageHistoryDatabaseRowWire,
) error {
	if len(rows) == 0 {
		return nil
	}
	authority, err := loadDatabaseRowPageAuthority(app, rows[0].ID)
	if errors.Is(err, errDatabaseRowPageNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	context, err := loadDatabaseQueryContext(app, storedDatabaseQueryJob{
		PrincipalID: readerID, WorkspaceID: authority.WorkspaceID, ContentOwnerID: authority.OwnerID,
		PageID: authority.ContainerPageID, DataSourceID: authority.DataSourceID,
	})
	if err != nil {
		return err
	}
	computed := []storedDatabaseQueryProperty{}
	for _, property := range context.Properties {
		if property.Type == graphValueTypeFormula || property.Type == graphValueTypeRollup {
			computed = append(computed, property)
		}
	}
	if shown != nil {
		kept := computed[:0]
		for _, property := range computed {
			for _, column := range shown {
				if column.ID == property.ID && column.Type == property.Type {
					kept = append(kept, property)
					break
				}
			}
		}
		computed = kept
	}
	if len(computed) == 0 {
		return nil
	}
	read := make([]storedDatabaseQueryRow, 0, len(rows))
	for _, row := range rows {
		values := make(map[string]graphRowValue, len(row.Values))
		for id, value := range row.Values {
			// With its spans, which tell a mention closed to the reader (rowAsRead).
			values[id] = graphRowValue{Type: value.Type, Value: value.Value, Spans: databaseStoredSpans(string(value.Spans))}
		}
		read = append(read, storedDatabaseQueryRow{ID: row.ID, Values: values})
	}
	dependencies, within, err := loadDatabaseRowsDependencyClosure(
		app, authority.OwnerID, authority.ContainerPageID, read, context, nil,
	)
	if err != nil || !within {
		return err
	}
	// A row of the version another of its rows relates to is read as the
	// version holds it, as a query's run reads its own rows
	// (database_query_closure_rows.go): left out, a rollup over a table's
	// rows related to each other (its lowest, its average) read only the row
	// working it out, and each row showed its own value.
	for _, row := range read {
		if _, found := dependencies[row.ID]; !found {
			dependencies[row.ID] = row
		}
	}
	for index, row := range read {
		if rows[index].Values == nil {
			continue
		}
		values, err := computeDatabaseRowValues(row, dependencies, context)
		if err != nil {
			return err
		}
		for _, property := range computed {
			if value, ok := values[property.ID]; ok {
				rows[index].Values[property.ID] = pageHistoryRowValue{Type: property.Type, Value: value.Value}
			}
		}
	}
	return nil
}
