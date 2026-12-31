package app

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property whose type changed converts its cells after the change, a turn
// of them at a time, and until its turn a cell keeps the value and the type it
// was written as: seconds for a database of some thousand rows. Whoever read
// such a cell by the property's new type meanwhile, a page through the API, a
// query, a search or an agent, was refused, or told an option's ID or
// nothing for a value that was there. So those readings read a cell whose
// turn hasn't come as its turn will (databasePropertyConversionReader): the
// value is the new type's from the moment the type is.
//
// A page on a screen goes on showing such a cell as empty until it is
// converted (graphRowValuesShown): what a screen is given it may write back,
// and a cell written since is the person's, no longer the conversion's to
// give back when the change is undone.

// databaseCellKey is a row's cell of a property.
type databaseCellKey struct{ RowID, PropertyID string }

// databaseConversionAhead reads the cells of one conversion still going on.
type databaseConversionAhead struct {
	history databasePropertyConversionHistory
	reader  *databasePropertyConversionReader
}

// databaseCellsAhead is what the conversions going on in these pages'
// databases leave in the cells of these rows: a cell converted already as it
// is, one whose turn hasn't come as its turn will make it, and a value of no
// type for one that is or will be empty. Pages that are nil are any page's. It
// has no key for a property whose
// type isn't changing, and is nil where none is, which one look at the
// conversions going on tells.
func databaseCellsAhead(app core.App, pages, rowIDs []string) (map[databaseCellKey]graphRowValue, error) {
	if len(rowIDs) == 0 {
		return nil, nil
	}
	conversions, err := databaseConversionsGoingOn(app, pages)
	if err != nil || len(conversions) == 0 {
		return nil, err
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	cells := map[databaseCellKey]graphRowValue{}
	for _, conversion := range conversions {
		ahead, err := databaseConversionReadAhead(app, conversion)
		if err != nil {
			return nil, err
		}
		if ahead == nil {
			continue
		}
		if err := ahead.read(app, string(encoded), rowIDs, cells); err != nil {
			return nil, err
		}
	}
	return cells, nil
}

// databaseConversionsGoingOn are the conversions with turns left on these
// pages, or on any where pages is nil, but for those of a property in Deleted
// properties, whose cells nothing reads.
func databaseConversionsGoingOn(app core.App, pages []string) ([]storedDatabasePropertyConversion, error) {
	conversions, on := []storedDatabasePropertyConversion{}, ""
	pages, err := databasePartPages(app, pages...)
	if err != nil {
		return nil, err
	}
	if pages != nil {
		on = ` AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`
	}
	err = app.DB().NewQuery(databasePropertyConversionSelect + `
		WHERE [[status]]={:pending}` + on + ` AND ` + databasePropertyNotTrashedSQL("{{leafen_database_property_conversions}}.[[property_id]]"),
	).Bind(dbx.Params{"pending": databasePropertyConversionPending, "pages": databaseQueryPagesJSON(pages)}).All(&conversions)
	return conversions, err
}

// databasePropertiesConverting are the properties of a page's databases whose
// cells are still converted, turn by turn.
func databasePropertiesConverting(app core.App, pageID string) (map[string]bool, error) {
	conversions, err := databaseConversionsGoingOn(app, []string{pageID})
	converting := make(map[string]bool, len(conversions))
	for _, conversion := range conversions {
		converting[conversion.PropertyID] = true
	}
	return converting, err
}

// databaseConversionReadAhead prepares a conversion's cells to be read, nil
// for one whose property changed under it, which its next turn settles.
func databaseConversionReadAhead(app core.App, conversion storedDatabasePropertyConversion) (*databaseConversionAhead, error) {
	property, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists || property.Type != conversion.ToType {
		return nil, err
	}
	history, err := loadDatabasePropertyConversionHistory(app, conversion)
	if err != nil {
		return nil, err
	}
	reader, err := newDatabasePropertyConversionReader(app, history, property.Config)
	if err != nil {
		return nil, err
	}
	return &databaseConversionAhead{history: history, reader: reader}, nil
}

// read adds the property's cells on these rows to cells.
func (ahead *databaseConversionAhead) read(app core.App, encoded string, rowIDs []string, cells map[databaseCellKey]graphRowValue) error {
	conversion := ahead.history.conversion
	after, err := databasePropertyConversionReadTo(app, conversion.ID)
	if err != nil {
		return err
	}
	types, narrowed, err := databasePropertyConversionCellsSQL(conversion)
	if err != nil {
		return err
	}
	stored := []struct {
		databasePropertyConversionCell
		Waiting bool `db:"waiting"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[cell]].[[row_id]],[[cell]].[[type]],[[cell]].[[value]],[[cell]].[[spans]],
			([[cell]].[[row_id]]>{:after} AND [[cell]].[[type]] IN (SELECT [[value]] FROM json_each({:fromTypes}))` + narrowed + `) AS [[waiting]]
		FROM {{leafen_database_row_values}} AS [[cell]]
		WHERE [[cell]].[[property_id]]={:propertyId} AND [[cell]].[[row_id]] IN (SELECT [[value]] FROM json_each({:rows}))
		ORDER BY [[cell]].[[row_id]]`,
	).Bind(dbx.Params{
		"after": after, "fromTypes": types, "propertyId": conversion.PropertyID, "rows": encoded,
	}).All(&stored); err != nil {
		return err
	}
	turn := databasePropertyConversionTurn{conversion: conversion, history: ahead.history, after: after}
	for _, rowID := range rowIDs {
		cells[databaseCellKey{rowID, conversion.PropertyID}] = graphRowValue{}
	}
	held := make(map[string]bool, len(stored))
	for _, cell := range stored {
		held[cell.RowID] = true
		if cell.Waiting {
			turn.originals = append(turn.originals, cell.databasePropertyConversionCell)
			continue
		}
		cells[databaseCellKey{cell.RowID, conversion.PropertyID}] = graphRowValue{
			Type: cell.Type, Value: json.RawMessage(cell.Value), Spans: databaseStoredSpans(cell.Spans),
		}
	}
	// A row with no value now has one again where a conversion before kept it
	// (databasePropertyConversionHistory.emptyRows).
	if len(ahead.history.converted()) > 0 {
		for _, rowID := range rowIDs {
			if rowID > after && !held[rowID] {
				turn.refilled = append(turn.refilled, databasePropertyConversionCell{RowID: rowID})
			}
		}
		slices.SortFunc(turn.refilled, func(a, b databasePropertyConversionCell) int { return strings.Compare(a.RowID, b.RowID) })
	}
	if err := turn.readStored(app); err != nil {
		return err
	}
	if err := ahead.reader.read(app, &turn); err != nil {
		return err
	}
	for _, cell := range turn.cells() {
		value := turn.produced[cell.RowID]
		if value == nil || !ahead.reader.settingsName(value) {
			continue
		}
		cells[databaseCellKey{cell.RowID, conversion.PropertyID}] = graphRowValue{
			Type: conversion.ToType, Value: value, Spans: turn.producedSpans[cell.RowID],
		}
	}
	return nil
}

// putDatabaseCellsAhead gives rows' values, by row and property, the cells
// the conversions going on in these pages' databases leave in them.
func putDatabaseCellsAhead(app core.App, pages, rowIDs []string, values map[string]map[string]graphRowValue) error {
	cells, err := databaseCellsAhead(app, pages, rowIDs)
	if err != nil {
		return err
	}
	for key, cell := range cells {
		row := values[key.RowID]
		switch {
		case cell.Type == "":
			delete(row, key.PropertyID)
		case row == nil:
			values[key.RowID] = map[string]graphRowValue{key.PropertyID: cell}
		default:
			row[key.PropertyID] = cell
		}
	}
	return nil
}

// loadGraphRowValuesAhead is loadGraphRowValues with each cell its property's
// change of type hasn't reached as the new type makes it: for a copy of the
// rows, a move of them to another database and an export, which the change
// doesn't reach after.
func loadGraphRowValuesAhead(app core.App, owner, pageID string, rowIDs []string) ([]storedGraphRowValue, error) {
	stored, err := loadGraphRowValues(app, owner, pageID, rowIDs)
	if err != nil {
		return nil, err
	}
	return withGraphCellsAhead(app, pageID, rowIDs, stored)
}

// withGraphCellsAhead is putDatabaseCellsAhead for rows of one page's stored
// cells.
func withGraphCellsAhead(app core.App, pageID string, rowIDs []string, stored []storedGraphRowValue) ([]storedGraphRowValue, error) {
	cells, err := databaseCellsAhead(app, []string{pageID}, rowIDs)
	if err != nil || len(cells) == 0 {
		return stored, err
	}
	kept := stored[:0]
	for _, value := range stored {
		if _, converting := cells[databaseCellKey{value.RowID, value.PropertyID}]; !converting {
			kept = append(kept, value)
		}
	}
	for key, cell := range cells {
		if cell.Type == "" {
			continue
		}
		spans, err := storedDatabaseSpans(cell.Spans)
		if err != nil {
			return nil, err
		}
		kept = append(kept, storedGraphRowValue{RowID: key.RowID, PropertyID: key.PropertyID, Type: cell.Type, Value: string(cell.Value), Spans: spans})
	}
	slices.SortFunc(kept, func(a, b storedGraphRowValue) int {
		return cmp.Or(strings.Compare(a.RowID, b.RowID), strings.Compare(a.PropertyID, b.PropertyID))
	})
	return kept, nil
}

// storedDatabaseSpans is a cell's spans as its row stores them, "" for none
// (databaseStoredSpans).
func storedDatabaseSpans(spans []graphTextSpan) (string, error) {
	if len(spans) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(spans)
	return string(encoded), err
}
