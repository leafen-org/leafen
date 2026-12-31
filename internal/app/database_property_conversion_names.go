package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePropertyConversionNamesIn are the names a conversion by actorID
// writes its values by, with that person's time zone, and the first read of
// them the database failed: a conversion sends that up rather than write a
// cell from a name it never read.
func databasePropertyConversionNamesIn(app core.App, actorID string) (databasePropertyConversionNames, func() error) {
	failure := &databaseNamesFailure{}
	zone, zoneRead := "", false
	return databasePropertyConversionNames{
		Zone: func() string {
			if !zoneRead {
				zone, zoneRead = loadAccountTimeZone(app, actorID), true
			}
			return zone
		},
		Person: databasePropertyConversionPersonName(app, func() string { return generatedNameLanguage(context.Background(), app, actorID) }, failure),
		Page:   func(id string) string { return databaseRowPageTitle(app, id) },
		Rows: func(dataSourceID string, ids, titles []string) databasePropertyConversionNamedRows {
			named, err := databasePropertyConversionRowsNamed(app, dataSourceID, ids, titles)
			if err != nil {
				failure.note(err)
			}
			return named
		},
	}, failure.err
}

// databaseNamesFailure keeps the first read of names the database failed.
type databaseNamesFailure struct{ failed error }

func (failure *databaseNamesFailure) note(err error) {
	if failure != nil && failure.failed == nil {
		failure.failed = err
	}
}

func (failure *databaseNamesFailure) err() error { return failure.failed }

// databasePropertyConversionPersonName is a person's name as a conversion
// writes it, for everyone who reads the cell: one without a name is worded as
// the app does (personWithoutName), never by their address. A read the
// database failed is noted in failure (nil for a reading that only reports).
func databasePropertyConversionPersonName(app core.App, language func() string, failure *databaseNamesFailure) func(string) string {
	return func(id string) string {
		record, found, err := findRecordByID(app, "users", id)
		if err != nil {
			failure.note(err)
			return ""
		}
		if !found {
			return ""
		}
		if name := accountNameFor(record, false); name != "" {
			return name
		}
		return personWithoutName(id, language())
	}
}
