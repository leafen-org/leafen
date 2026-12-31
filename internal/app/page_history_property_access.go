package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's history shows what its reader may see now under the databases'
// property access rules (database_property_access.go), whatever the rules
// were when a version was made — the current rules: a row page's values, a
// database's rows as they stood and
// the lines naming a changed value leave out what the reader may not see,
// and a property shown to nobody in their place leaves a database's columns.

type pageHistoryPropertyAccess struct {
	reader  *databasePropertyAccessReader
	sources map[string]string
}

// newPageHistoryPropertyAccess reads the rules of the properties' databases
// for one reader; nil where none has a rule. A property deleted for good keeps
// its rule for the versions that hold it.
func newPageHistoryPropertyAccess(app core.App, readerID string, propertyIDs []string) (*pageHistoryPropertyAccess, error) {
	if len(propertyIDs) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(propertyIDs)
	if err != nil {
		return nil, err
	}
	stored := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]] FROM {{leafen_database_properties}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION SELECT [[property_id]], [[data_source_id]] FROM {{leafen_database_property_access}}
		WHERE [[property_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&stored); err != nil {
		return nil, err
	}
	sources := map[string]string{}
	distinct := []string{}
	seen := map[string]bool{}
	for _, property := range stored {
		sources[property.ID] = property.DataSourceID
		if !seen[property.DataSourceID] {
			seen[property.DataSourceID] = true
			distinct = append(distinct, property.DataSourceID)
		}
	}
	reader, err := newDatabasePropertyAccessReader(app, readerID, distinct)
	if err != nil || reader == nil {
		return nil, err
	}
	return &pageHistoryPropertyAccess{reader: reader, sources: sources}, nil
}

// hidesValue is whether the reader may not see the property's value in the
// row (nil values: in no row in particular).
func (access *pageHistoryPropertyAccess) hidesValue(rowID, propertyID string, values map[string]pageHistoryRowValue) (bool, error) {
	if access == nil {
		return false, nil
	}
	source := access.sources[propertyID]
	if !access.reader.restricted(source, propertyID) {
		return false, nil
	}
	var row *databasePropertyAccessRow
	if values != nil {
		row = &databasePropertyAccessRow{ID: rowID, People: func(id string) []string { return peopleInValue(values[id].Value) }}
	}
	level, err := access.reader.level(source, propertyID, row)
	return !propertyAccessShowsValues(level), err
}

// gone is whether the property shows the reader in no row.
func (access *pageHistoryPropertyAccess) gone(propertyID string) (bool, error) {
	source := access.sources[propertyID]
	if !access.reader.restricted(source, propertyID) {
		return false, nil
	}
	shown, err := access.reader.propertyShown(source, propertyID)
	return !shown, err
}

func (access *pageHistoryPropertyAccess) redactValues(rowID string, values map[string]pageHistoryRowValue) error {
	hidden := []string{}
	for propertyID := range values {
		hides, err := access.hidesValue(rowID, propertyID, values)
		if err != nil {
			return err
		}
		if hides {
			hidden = append(hidden, propertyID)
		}
	}
	for _, propertyID := range hidden {
		// One worked out for the version says it is empty: with none, its
		// preview works it out itself, from what the reader was given.
		if kind := values[propertyID].Type; kind == graphValueTypeFormula || kind == graphValueTypeRollup {
			values[propertyID] = pageHistoryRowValue{Type: kind, Value: json.RawMessage(`""`)}
			continue
		}
		delete(values, propertyID)
	}
	return nil
}

// redactPageHistorySnapshot applies the rules to a version as it stood, and
// leaves out of it the sources on other pages the reader may not read
// now (page_history_linked_source_access.go) and the unlinked items the
// reader has no role in now (database_row_unlinked_access.go).
func redactPageHistorySnapshot(app core.App, readerID, pageID string, response *pageHistorySnapshotResponse) error {
	if err := hidePageHistoryUnreadableSources(app, readerID, pageID, response); err != nil {
		return err
	}
	rowIDs := []string{}
	for _, database := range response.databaseTables() {
		for _, row := range database.Rows {
			rowIDs = append(rowIDs, row.ID)
		}
	}
	items, err := unlinkedRowAccessFor(app, readerID, rowIDs)
	if err != nil {
		return err
	}
	if items != nil {
		for _, database := range response.databaseTables() {
			rows := database.Rows[:0]
			for _, row := range database.Rows {
				if !items.hides(row.ID) {
					rows = append(rows, row)
				}
			}
			database.Rows = rows
			database.hideRowsFromOrders()
		}
	}
	// Its relations without the rows no one sees now (page_history_relation_targets.go).
	if err := hidePageHistoryRelationTargetsOutOfSight(app, response); err != nil {
		return err
	}
	if response.RelationRowTitles, response.RelationRowIcons, err = pageHistoryRelationRows(app, readerID, response); err != nil {
		return err
	}
	if err := redactPageHistoryPropertyValues(app, readerID, pageID, response); err != nil {
		return err
	}
	// Its formulas and rollups worked out from what the reader may see, then left out where they may not see them.
	if err := fillPageHistoryComputedValues(app, readerID, pageID, response); err != nil {
		return err
	}
	if err := redactPageHistoryPropertyValues(app, readerID, pageID, response); err != nil {
		return err
	}
	return pageHistorySettingsAsShown(app, readerID, pageID, response)
}

// redactPageHistoryPropertyValues leaves out of a version the values of the
// properties the reader may not see, and of its databases the properties gone.
func redactPageHistoryPropertyValues(app core.App, readerID, pageID string, response *pageHistorySnapshotResponse) error {
	named := map[string]bool{}
	for propertyID := range response.Values {
		named[propertyID] = true
	}
	for _, database := range response.databaseTables() {
		for _, property := range database.Properties {
			named[property.ID] = true
		}
		// A page may hold a value of a property deleted since.
		for _, row := range database.Rows {
			for propertyID := range row.Values {
				named[propertyID] = true
			}
		}
	}
	access, err := newPageHistoryPropertyAccess(app, readerID, slices.Collect(maps.Keys(named)))
	if err != nil || access == nil {
		return err
	}
	if err := access.redactValues(pageID, response.Values); err != nil {
		return err
	}
	for _, database := range response.databaseTables() {
		for _, row := range database.Rows {
			if err := access.redactValues(row.ID, row.Values); err != nil {
				return err
			}
		}
		kept := database.Properties[:0]
		for _, property := range database.Properties {
			if gone, err := access.gone(property.ID); err != nil {
				return err
			} else if !gone {
				kept = append(kept, property)
			}
		}
		database.Properties = kept
	}
	return nil
}

// redactPageHistoryChanges leaves out the lines naming a value the reader
// may not see, and the changes to an unlinked item they have no role in.
func redactPageHistoryChanges(app core.App, readerID string, changes []pageHistoryChangeWire) ([]pageHistoryChangeWire, error) {
	itemIDs := []string{}
	for _, change := range changes {
		if change.ItemID != "" {
			itemIDs = append(itemIDs, change.ItemID)
		}
	}
	items, err := unlinkedRowAccessFor(app, readerID, itemIDs)
	if err != nil {
		return nil, err
	}
	if items != nil {
		shown := changes[:0]
		for _, change := range changes {
			if !items.hides(change.ItemID) {
				shown = append(shown, change)
			}
		}
		changes = shown
	}
	propertyIDs := []string{}
	for _, change := range changes {
		for _, line := range change.RowValues {
			propertyIDs = append(propertyIDs, line.PropertyID)
		}
	}
	access, err := newPageHistoryPropertyAccess(app, readerID, propertyIDs)
	if err != nil || access == nil {
		return changes, err
	}
	for index := range changes {
		kept := changes[index].RowValues[:0]
		for _, line := range changes[index].RowValues {
			if hides, err := access.hidesValue(changes[index].ItemID, line.PropertyID, nil); err != nil {
				return nil, err
			} else if !hides {
				kept = append(kept, line)
			}
		}
		changes[index].RowValues = kept
	}
	return changes, nil
}
