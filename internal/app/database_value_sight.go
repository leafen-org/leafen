package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether someone sees a value a database page holds, under its property's
// access rule (database_property_access.go), told by the page and the property
// alone: what tells of a value anywhere but in the page's and the database's
// own reads asks here — a file standing in it (product_file_closed_values.go),
// a discussion on it (comment_closed_values.go), a notice of its change
// (notification_closed_values.go), a page it mentions (page_backlinks.go).

// databaseValueSight tells which values of database pages a reader sees, asked
// of many: the rules of a property are read once.
type databaseValueSight struct {
	app      core.App
	readerID string
	// ruled are the properties asked about, with the data source of each a rule
	// may cover, "" for the rest (source).
	ruled map[string]string
	// readers are the rules of the data sources asked about twice; nil for one
	// asked about once.
	readers map[string]*databasePropertyAccessReader
	// ruleless are the data sources asked about that no rule covers.
	ruleless map[string]bool
	// pages are the database pages a database's properties are asked of, where
	// they are asked of some: someone given one alone, its database closed to
	// them, has those it shows them (databasePropertyAccessReader.role).
	pages []string
}

func newDatabaseValueSight(app core.App, readerID string) *databaseValueSight {
	return &databaseValueSight{app: app, readerID: readerID, ruled: map[string]string{},
		readers: map[string]*databasePropertyAccessReader{}, ruleless: map[string]bool{}}
}

// databaseValueShown is whether the reader sees the value a database page
// holds in a property (databaseValueSight.shows).
func databaseValueShown(app core.App, readerID, rowID, propertyID string) (bool, error) {
	return newDatabaseValueSight(app, readerID).shows(rowID, propertyID)
}

// source is the data source of a property a rule may cover, itself or through
// what a formula or rollup reads; "" for any other. Values are asked about
// often and few properties have a rule, which one read by its key tells. One
// deleted for good keeps its rule, for what was written of it.
func (sight *databaseValueSight) source(propertyID string) (string, error) {
	sourceID, asked := sight.ruled[propertyID]
	if asked {
		return sourceID, nil
	}
	if _, err := queryRow(sight.app.DB().NewQuery(`
		SELECT [[property]].[[data_source_id]] FROM {{leafen_database_properties}} AS [[property]]
		LEFT JOIN {{leafen_database_property_access}} AS [[rule]]
			ON [[rule]].[[data_source_id]] = [[property]].[[data_source_id]] AND [[rule]].[[property_id]] = [[property]].[[id]]
		WHERE [[property]].[[id]] = {:id} AND ([[rule]].[[property_id]] IS NOT NULL OR [[property]].[[type]] IN ('formula', 'rollup'))
		UNION ALL SELECT [[data_source_id]] FROM {{leafen_database_property_access}} WHERE [[property_id]] = {:id}
		LIMIT 1
	`).Bind(dbx.Params{"id": propertyID}), &sourceID); err != nil {
		return "", err
	}
	sight.ruled[propertyID] = sourceID
	return sourceID, nil
}

// shows is whether the reader sees the value a database page holds in a
// property; with no page ("") a template's, which names nobody a rule may let
// in by a person property.
func (sight *databaseValueSight) shows(rowID, propertyID string) (bool, error) {
	level, err := sight.level(rowID, propertyID)
	return err == nil && propertyAccessShowsValues(level), err
}

// edits is whether the reader may change it; with no page, one that is no page
// of the database yet, where no person property lets them.
func (sight *databaseValueSight) edits(rowID, propertyID string) (bool, error) {
	level, err := sight.level(rowID, propertyID)
	return err == nil && propertyAccessEditsValues(level), err
}

func (sight *databaseValueSight) level(rowID, propertyID string) (string, error) {
	sourceID, err := sight.source(propertyID)
	if err != nil || sourceID == "" {
		return propertyAccessEdit, err
	}
	reader, err := sight.reader(sourceID, rowID)
	if err != nil || !reader.restricted(sourceID, propertyID) {
		return propertyAccessEdit, err
	}
	var row *databasePropertyAccessRow
	if rowID != "" {
		// Only a rule that names people by a property reads the page's values.
		if row = (&databasePropertyAccessRow{ID: rowID, People: func(string) []string { return nil }}); reader.variesByPerson(sourceID, propertyID) {
			if row, err = storedPropertyAccessRow(sight.app, rowID); err != nil {
				return "", err
			}
		}
	}
	return reader.level(sourceID, propertyID, row)
}

// databasePropertySight is what a property shows someone in its database as a
// whole: whether it is there for them, by its name; whether they see its
// values and may change them, in some of its pages at least.
type databasePropertySight struct{ Named, Values, Edits bool }

// property is what a property shows the reader in its database as a whole.
func (sight *databaseValueSight) property(propertyID string) (databasePropertySight, error) {
	open := databasePropertySight{Named: true, Values: true, Edits: true}
	sourceID, err := sight.source(propertyID)
	if err != nil || sourceID == "" {
		return open, err
	}
	reader, err := sight.reader(sourceID, "")
	if err != nil || !reader.restricted(sourceID, propertyID) {
		return open, err
	}
	if err := reader.readsRowsAlone(sourceID); err != nil {
		return databasePropertySight{}, err
	}
	named, err := reader.propertyShown(sourceID, propertyID)
	if err != nil || !named {
		return databasePropertySight{}, err
	}
	if reader.variesByPerson(sourceID, propertyID) {
		return open, nil
	}
	level, err := reader.level(sourceID, propertyID, nil)
	return databasePropertySight{Named: true, Values: propertyAccessShowsValues(level), Edits: propertyAccessEditsValues(level)}, err
}

// hidesProperty is whether some property of a data source shows the reader
// nothing, not even its name.
func (sight *databaseValueSight) hidesProperty(dataSourceID string) (bool, error) {
	reader, err := sight.reader(dataSourceID, "")
	if err != nil || reader == nil {
		return false, err
	}
	for propertyID := range reader.rules[dataSourceID] {
		if shown, err := reader.propertyShown(dataSourceID, propertyID); err != nil || !shown {
			return err == nil, err
		}
	}
	return false, nil
}

// reader is the rules of a data source as they stand for one of its pages:
// for that page alone the first time, and from the second for them all; nil
// for one that has none.
func (sight *databaseValueSight) reader(sourceID, rowID string) (*databasePropertyAccessReader, error) {
	reader, asked := sight.readers[sourceID]
	if reader != nil || sight.ruleless[sourceID] {
		return reader, nil
	}
	var err error
	if !asked {
		sight.readers[sourceID] = nil
		rowIDs := []string{}
		if rowID != "" {
			rowIDs = append(rowIDs, rowID)
		}
		reader, err = newDatabasePropertyAccessReaderOfRows(sight.app, sight.readerID, []string{sourceID}, rowIDs)
	} else {
		reader, err = newDatabasePropertyAccessReader(sight.app, sight.readerID, []string{sourceID})
		sight.readers[sourceID] = reader
	}
	if err == nil && reader == nil {
		sight.ruleless[sourceID] = true
	} else if err == nil && len(sight.pages) > 0 {
		reader.items = sight.pages
	}
	return reader, err
}

// showsEvery is whether the reader sees every value of a database page.
func (sight *databaseValueSight) showsEvery(rowID string) (bool, error) {
	ruled := []string{}
	if err := queryColumn(sight.app.DB().NewQuery(`
		SELECT [[rule]].[[property_id]] FROM {{leafen_database_rows}} AS [[row]]
		CROSS JOIN {{leafen_database_property_access}} AS [[rule]] ON [[rule]].[[data_source_id]] = [[row]].[[data_source_id]]
		WHERE [[row]].[[id]] = {:id} ORDER BY [[rule]].[[property_id]]
	`).Bind(dbx.Params{"id": rowID}), &ruled); err != nil {
		return false, err
	}
	for _, propertyID := range ruled {
		if shown, err := sight.shows(rowID, propertyID); err != nil || !shown {
			return false, err
		}
	}
	return true, nil
}

// databaseValuePlace is where a value stands: a database page and a property.
type databaseValuePlace struct {
	RowID      string `db:"row_id"`
	PropertyID string `db:"property_id"`
}

// anyPropertyAccessRule is whether any database of the server has a property
// access rule: without one every value shows to who reads its page.
func anyPropertyAccessRule(app core.App) (bool, error) {
	ruled := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_property_access}})`).Row(&ruled)
	return ruled, err
}
