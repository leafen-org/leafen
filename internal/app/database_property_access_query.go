package app

import (
	"errors"
	"maps"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database query under the source's property access rules
// (database_property_access.go), as views keep them: a view that filters,
// sorts or groups by a property that shows the person nothing doesn't open for
// them; a filter or sort by one that shows its name alone reads every row as
// having no value there, as its cells read to them, and so does a value a rule
// shows them in some rows only, in the others. A search reads only the values
// they may see in each row, and the rows it answers leave out what they may not
// see.

// refuseHiddenQueryProperties refuses a query that filters or sorts by a
// property that shows the person nothing.
func (context databaseQueryContext) refuseHiddenQueryProperties(sorts []databaseQuerySort, filters *databaseQueryFilterGroup) error {
	for _, propertyID := range context.restrictedQueryProperties(sorts, filters) {
		shown, err := context.Access.propertyShown(context.DataSourceID, propertyID)
		if err != nil {
			return err
		}
		if !shown {
			return errors.New(errorCodeDatabaseQueryPropertyHidden)
		}
	}
	return nil
}

// databaseQueryFilterProperties are the properties a filter group compares.
func databaseQueryFilterProperties(group *databaseQueryFilterGroup) []string {
	properties := []string{}
	if group == nil {
		return properties
	}
	for _, filter := range group.Filters {
		properties = append(properties, filter.PropertyID)
	}
	for index := range group.Groups {
		properties = append(properties, databaseQueryFilterProperties(&group.Groups[index])...)
	}
	return properties
}

// restrictedQueryProperties are those of the properties a query filters and
// sorts by that have a rule.
func (context databaseQueryContext) restrictedQueryProperties(sorts []databaseQuerySort, filters *databaseQueryFilterGroup) []string {
	if context.Access == nil {
		return nil
	}
	properties := databaseQueryFilterProperties(filters)
	for _, sort := range sorts {
		properties = append(properties, sort.PropertyID)
	}
	return slices.DeleteFunc(properties, func(propertyID string) bool {
		return !context.Access.restricted(context.DataSourceID, propertyID)
	})
}

// rowAsCompared is a row as the query's filters and sorts read it: the values
// the person may not see of the properties they name read as none, never as
// a default the row would read without one (databaseValueAsRead).
func (context databaseQueryContext) rowAsCompared(row databaseQueryRow, plan databaseQueryPlan) databaseQueryRow {
	read, cloned := row, false
	for _, propertyID := range plan.Restricted {
		if !context.hidesQueryValue(row, propertyID) {
			continue
		}
		if !cloned {
			read.Values, read.Computed, cloned = maps.Clone(row.Values), maps.Clone(row.Computed), true
			if read.Computed == nil {
				read.Computed = map[string]databaseComputedValue{}
			}
		}
		delete(read.Values, propertyID)
		read.Computed[propertyID] = databaseComputedValue{}
	}
	return read
}

// hidesQueryValue is whether the person may not see the row's value.
func (context databaseQueryContext) hidesQueryValue(row databaseQueryRow, propertyID string) bool {
	if context.Access == nil || !context.Access.restricted(context.DataSourceID, propertyID) {
		return false
	}
	level, err := context.Access.level(context.DataSourceID, propertyID, databaseQueryAccessRow(row))
	return err != nil || !propertyAccessShowsValues(level)
}

func databaseQueryAccessRow(row databaseQueryRow) *databasePropertyAccessRow {
	return &databasePropertyAccessRow{ID: row.ID, CreatedBy: row.CreatedBy, People: func(propertyID string) []string {
		value, ok := row.Values[propertyID]
		if !ok {
			return nil
		}
		return peopleInValue(value.Value)
	}}
}

// redactDatabaseQueryRows takes from the query's rows what the person may
// not see, naming what they may see but not change, and the unlinked items
// they may not change (database_row_unlinked_access.go). The values of
// properties in Deleted properties go first, as from a page's read and the
// content graph (database_property_trash_values.go): no one reads them, the
// rules naming a person property among them neither.
func redactDatabaseQueryRows(app core.App, readerID, dataSourceID string, rows []databaseQueryRow) error {
	if len(rows) == 0 {
		return nil
	}
	if err := withoutDeletedQueryValues(app, rows); err != nil {
		return err
	}
	items, err := loadDatabaseRowAccess(app, readerID, []string{dataSourceID})
	if err != nil {
		return err
	}
	ids := make([]string, len(rows))
	for index, row := range rows {
		ids[index] = row.ID
	}
	if items, err = items.withRowsAlone(app, readerID, []string{dataSourceID}, ids); err != nil {
		return err
	}
	for index := range rows {
		rows[index].ReadOnlyForMe = items.readOnly(rows[index].ID)
	}
	if err := markQueryRowsEditedByOwnShare(app, readerID, dataSourceID, rows); err != nil {
		return err
	}
	reader, err := newDatabasePropertyAccessReader(app, readerID, []string{dataSourceID})
	if err != nil || reader == nil {
		return err
	}
	if err := reader.readsRowsAlone(dataSourceID); err != nil {
		return err
	}
	for index := range rows {
		row := &rows[index]
		accessRow := databaseQueryAccessRow(*row)
		decisions := map[string]string{}
		for _, propertyID := range reader.restrictedProperties(dataSourceID) {
			if decisions[propertyID], err = reader.level(dataSourceID, propertyID, accessRow); err != nil {
				return err
			}
		}
		for propertyID, level := range decisions {
			if !propertyAccessShowsValues(level) {
				delete(row.Values, propertyID)
				delete(row.Computed, propertyID)
				// A formula or rollup reading a hidden value shows empty, not as hidden, and is named as such.
				if own, err := reader.ownLevel(dataSourceID, propertyID, accessRow); err != nil {
					return err
				} else if propertyAccessShowsValues(own) {
					row.EmptyValues = append(row.EmptyValues, propertyID)
					continue
				}
				if shown, err := reader.propertyShown(dataSourceID, propertyID); err != nil {
					return err
				} else if shown {
					row.HiddenValues = append(row.HiddenValues, propertyID)
				}
			} else if !propertyAccessEditsValues(level) {
				row.ReadOnlyValues = append(row.ReadOnlyValues, propertyID)
			}
		}
		sort.Strings(row.HiddenValues)
		sort.Strings(row.ReadOnlyValues)
		sort.Strings(row.EmptyValues)
	}
	return nil
}
