package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePropertyConversionOperations are the graph operations of a turn:
// each cell as the rules read it (databasePropertyConversionReader), and the
// property where its cells made it options it didn't have.
func databasePropertyConversionOperations(
	app core.App, turn *databasePropertyConversionTurn,
) ([]graphOperation, error) {
	conversion := turn.conversion
	stored, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists {
		return nil, errors.Join(errDatabasePropertyConversionSettled, err)
	}
	reader, err := newDatabasePropertyConversionReader(app, turn.history, stored.Config)
	if err != nil {
		return nil, err
	}
	if err := reader.read(app, turn); err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, cell := range turn.cells() {
		value := turn.produced[cell.RowID]
		if value == nil {
			// A cell refilled as nothing has none to clear.
			if cell.original {
				turn.cleared = append(turn.cleared, databaseMutationCell{
					RowID: cell.RowID, PropertyID: conversion.PropertyID, DataSourceID: conversion.DataSourceID,
				})
			}
			continue
		}
		row, err := databaseRowRecordOperation(app, conversion.PageID, cell.RowID)
		if err != nil {
			return nil, err
		}
		row.Values = map[string]graphRowValue{conversion.PropertyID: {Type: conversion.ToType, Value: value, Spans: turn.producedSpans[cell.RowID]}}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: &row})
	}
	// The turn names the property only when its cells made it new options, or
	// it writes no cell: named as it was, the property listed the change as
	// one still converting cells, and every page reading the database read
	// its whole graph again after each turn (graphChangeParts).
	config, err := reader.settingsMade()
	if err != nil || config == nil && len(operations) > 0 {
		return operations, err
	}
	if config == nil {
		if config, err = json.Marshal(reader.target); err != nil {
			return nil, err
		}
	}
	property := graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
		ID: conversion.PropertyID, DataSourceID: conversion.DataSourceID, Type: conversion.ToType,
		Name: stored.Name, Position: stored.Position, Config: config,
	}}
	return append([]graphOperation{property}, operations...), nil
}
