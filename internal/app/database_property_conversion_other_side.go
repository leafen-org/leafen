package app

import (
	"encoding/json"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A two-way relation made another type lets its other side go on as a
// one-way relation, which people go on changing: they relate rows there and
// let rows go. Made a relation again by an undo, it names that side again,
// and the two hold the same links. What the other side let go meanwhile
// isn't given back by the links the cells kept, and what it related
// meanwhile comes to the rows here once their cells are all read, those that
// held nothing too. A cell written here meanwhile still goes by what was
// written (settleDatabasePropertyConversionLinks). Undoing what made it a
// relation in the first place takes the other side with it, as undoing a new
// two-way relation does (databaseRelationMakingUndone).

// databasePropertyConversionOtherSide is the other side a property made a
// relation again names, a relation of its own to this data source that no
// other relation pairs with; "" for none.
func databasePropertyConversionOtherSide(app core.App, conversion storedDatabasePropertyConversion, config map[string]any) (databaseRelationPair, bool, error) {
	if conversion.ToType != graphValueTypeRelation {
		return databaseRelationPair{}, false, nil
	}
	pair := databaseRelationPairOf(conversion.PropertyID, conversion.DataSourceID, graphValueTypeRelation, config)
	if pair == nil || pair.selfPaired(conversion.PropertyID) {
		return databaseRelationPair{}, false, nil
	}
	side, sideConfig, exists, err := loadDatabaseRelationPairTargetProperty(app, conversion.Owner, pair.PairPropertyID)
	if err != nil || !exists || side.Type != graphValueTypeRelation || side.DataSourceID != pair.TargetDataSourceID ||
		sideConfig["relationDatabaseId"] != conversion.DataSourceID {
		return databaseRelationPair{}, false, err
	}
	if named, _ := sideConfig["relatedPropertyId"].(string); named != "" && named != conversion.PropertyID {
		return databaseRelationPair{}, false, nil
	}
	return *pair, true, nil
}

// databasePropertyConversionLetGo are, of a turn's rows whose kept links were
// made while they paired with that same side, the links it let go meanwhile:
// a row still in its data source that relates the one here no more.
func databasePropertyConversionLetGo(
	app core.App, turn *databasePropertyConversionTurn, config map[string]any,
) (map[string]map[string]bool, error) {
	pair, named, err := databasePropertyConversionOtherSide(app, turn.conversion, config)
	if err != nil || !named {
		return nil, err
	}
	kept := map[string][]string{}
	for rowID, had := range turn.linked {
		ids := []string{}
		if had.config["relatedPropertyId"] == pair.PairPropertyID && had.config["relationDatabaseId"] == pair.TargetDataSourceID &&
			json.Unmarshal(had.value, &ids) == nil && len(ids) > 0 {
			kept[rowID] = ids
		}
	}
	if len(kept) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		RowID    string `db:"row_id"`
		TargetID string `db:"target_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[here]].[[key]] AS [[row_id]], [[link]].[[value]] AS [[target_id]]
		FROM json_each({:kept}) [[here]], json_each([[here]].[[value]]) [[link]]
		JOIN {{leafen_database_rows}} [[there]] ON [[there]].[[id]] = [[link]].[[value]]
			AND [[there]].[[owner]] = {:owner} AND [[there]].[[data_source_id]] = {:target}
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_database_relation_items}} [[item]]
			WHERE [[item]].[[owner]] = {:owner} AND [[item]].[[row_id]] = [[there]].[[id]]
				AND [[item]].[[property_id]] = {:side} AND [[item]].[[target_row_id]] = [[here]].[[key]])
	`).Bind(dbx.Params{
		"kept": string(encoded), "owner": turn.conversion.Owner, "target": pair.TargetDataSourceID, "side": pair.PairPropertyID,
	}).All(&rows); err != nil {
		return nil, err
	}
	gone := map[string]map[string]bool{}
	for _, row := range rows {
		if gone[row.RowID] == nil {
			gone[row.RowID] = map[string]bool{}
		}
		gone[row.RowID][row.TargetID] = true
	}
	return gone, nil
}

// withoutDatabasePropertyConversionLetGo is a relation's value without the
// links its other side let go, nil for none left.
func withoutDatabasePropertyConversionLetGo(value json.RawMessage, gone map[string]bool) (json.RawMessage, error) {
	if len(gone) == 0 || len(value) == 0 {
		return value, nil
	}
	ids, left := []string{}, []string{}
	if err := json.Unmarshal(value, &ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if !gone[id] {
			left = append(left, id)
		}
	}
	if len(left) == 0 {
		return nil, nil
	}
	return json.Marshal(left)
}

// gatherDatabasePropertyConversionLinks asks, the property's cells all read,
// for what its other side relates to come to the rows here
// (databaseRelationPairPayload.Gather), once the two name each other.
func gatherDatabasePropertyConversionLinks(app core.App, turn databasePropertyConversionTurn) error {
	conversion := turn.conversion
	if !turn.complete || conversion.ToType != graphValueTypeRelation {
		return nil
	}
	property, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists {
		return err
	}
	pair, named, err := databasePropertyConversionOtherSide(app, conversion, property.Config)
	if err != nil || !named {
		return err
	}
	return admitDatabaseRelationPairWork(app, conversion.Owner, conversion.WorkspaceID, conversion.ActorID,
		"property-conversion-gather:"+conversion.ID+":"+strconv.Itoa(conversion.Processed),
		[]databaseRelationPairWork{{Kind: databaseRelationPairEnsure, Payload: databaseRelationPairPayload{
			SourceDataSourceID: conversion.DataSourceID, PropertyID: conversion.PropertyID,
			TargetDataSourceID: pair.TargetDataSourceID, PairPropertyID: pair.PairPropertyID, Gather: true,
		}}})
}

// databaseRelationMakingUndone tells whether a relation changes back to the
// type it had by an undo of the change that made it one: the property's last
// type change, marked undone as this one is planned
// (restoreDatabasePropertyConversion). A relation that came back by an undo
// had its other side before.
func databaseRelationMakingUndone(app core.App, propertyID, toType string) (bool, error) {
	last := struct {
		Undone int `db:"undone"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT ([[undone_by_undo]] = 1 AND [[status]] = 'restored' AND [[restore_of]] IS NULL
			AND [[to_type]] = {:relation} AND [[from_type]] = {:toType}) AS [[undone]]
		FROM {{leafen_database_property_conversions}} WHERE [[property_id]] = {:propertyId}
		ORDER BY [[created_at]] DESC, rowid DESC LIMIT 1
	`).Bind(dbx.Params{"relation": graphValueTypeRelation, "toType": toType, "propertyId": propertyID}), &last)
	return found && last.Undone == 1, err
}
