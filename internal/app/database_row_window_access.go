package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A read that shows some items of its databases — a page graph's window, a
// row's own page — decides the reader's role in those items alone, each
// found by its key, however many of their databases' items are unlinked
// (database_row_unlinked_access.go). Before 2026-11-20 each window of a
// database page read every unlinked page of its workspace and authorized
// every unlinked item of its databases, again where a property of theirs
// has an access rule, to decide the few the window held.

// loadDatabaseWindowRowAccess is loadDatabaseRowAccess for the given items
// of the data sources alone: whether each is unlinked, or under one that is in
// its wiki, and the reader's role in those that are. Any other item reads as a
// linked one.
func loadDatabaseWindowRowAccess(app core.App, readerID string, dataSourceIDs, rowIDs []string) (*databaseRowAccess, error) {
	if len(dataSourceIDs) == 0 {
		return nil, nil
	}
	apart := []string{}
	if len(rowIDs) > 0 {
		rows, err := json.Marshal(rowIDs)
		if err != nil {
			return nil, err
		}
		sources, err := json.Marshal(dataSourceIDs)
		if err != nil {
			return nil, err
		}
		// From the items asked about to their pages, and up from each to an
		// unlink, all by key (CROSS JOIN keeps that order).
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[page]].[[id]] FROM json_each({:rows}) [[asked]]
			CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[asked]].[[value]]
			WHERE [[page]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
				AND ` + databaseRowApartSQL("[[page]].[[id]]") + `
			ORDER BY [[page]].[[id]]
		`).Bind(dbx.Params{"rows": string(rows), "sources": string(sources)}).Column(&apart); err != nil {
			return nil, err
		}
	}
	return newDatabaseRowAccess(app, readerID, apart)
}

// newDatabasePropertyAccessReaderOfRows is newDatabasePropertyAccessReader
// for a read of the given items of the data sources alone.
func newDatabasePropertyAccessReaderOfRows(app core.App, readerID string, dataSourceIDs, rowIDs []string) (*databasePropertyAccessReader, error) {
	reader, err := newDatabasePropertyAccessReaderRows(app, readerID, dataSourceIDs,
		func(app core.App, readerID string, sources []string) (*databaseRowAccess, error) {
			return loadDatabaseWindowRowAccess(app, readerID, sources, rowIDs)
		})
	if reader != nil {
		reader.items = rowIDs
	}
	return reader, err
}

// widestShown is the reader's widest role in the items of the data source the
// read shows.
func (reader *databasePropertyAccessReader) widestShown(dataSourceID string) (databaseSourceRole, error) {
	widest := databaseSourceRole{}
	shown, err := json.Marshal(reader.items)
	if err != nil {
		return widest, err
	}
	rowIDs := []string{}
	if err := queryColumn(reader.app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM json_each({:items}) [[item]]
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[item]].[[value]] AND [[page]].[[data_source_id]] = {:dataSourceId}
	`).Bind(dbx.Params{"items": string(shown), "dataSourceId": dataSourceID}), &rowIDs); err != nil {
		return widest, err
	}
	for _, rowID := range rowIDs {
		role, err := reader.role(dataSourceID, rowID)
		if err != nil {
			return widest, err
		}
		if role.Role > widest.Role {
			widest = role
		}
		if widest.Role >= pageAccessRoleFullAccess {
			break
		}
	}
	return widest, nil
}
