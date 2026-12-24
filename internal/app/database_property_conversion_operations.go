package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePropertyConversionOperations are the graph operations of a turn:
// the property with the options its cells made, and each cell as the rules
// read it.
func databasePropertyConversionOperations(
	app core.App, turn *databasePropertyConversionTurn,
) ([]graphOperation, error) {
	conversion := turn.conversion
	stored, exists, err := loadDatabasePropertyRecord(app, conversion.PageID, conversion.PropertyID)
	if err != nil || !exists {
		return nil, errors.Join(errDatabasePropertyConversionSettled, err)
	}
	fromConfig := turn.ownConfig
	if fromConfig == nil {
		fromConfig = map[string]any{}
		if json.Unmarshal([]byte(conversion.FromConfig), &fromConfig) != nil {
			return nil, errNotionDatabaseRowPageProjectionInvalid
		}
	}
	targetConfig := stored.Config
	if targetConfig == nil {
		targetConfig = map[string]any{}
	}
	// The settings as they are before the turn's cells make options.
	settings, err := json.Marshal(targetConfig)
	if err != nil {
		return nil, err
	}
	names, namesFailed := databasePropertyConversionNamesIn(app, conversion.ActorID)
	rules, err := databasePropertyConversionRulesFor(conversion.ListedOptions, conversion.FromType, conversion.ToType,
		fromConfig, targetConfig, names)
	if err != nil {
		return nil, err
	}
	// Each cell converts from the value it keeps through changes of type, by
	// the rules from the type that value was written as; options any of them
	// make are the target's for the next.
	options := rules.Options()
	read := func(value databasePropertyConversionStored) (json.RawMessage, []graphTextSpan, error) {
		if len(value.value) == 0 {
			return nil, nil, nil
		}
		if value.valueType == conversion.ToType && !conversion.ListedOptions {
			// Back in the type it was written as, a value is itself.
			if conversion.ToType != graphValueTypeRichText {
				return value.value, nil, nil
			}
			return value.value, databasePropertyConversionSpans(value.spans), nil
		}
		target := make(map[string]any, len(targetConfig)+1)
		for key, setting := range targetConfig {
			target[key] = setting
		}
		items := make([]any, 0, len(options))
		for _, option := range options {
			items = append(items, option)
		}
		target["options"] = items
		cellRules, err := databasePropertyConversionRulesFor(conversion.ListedOptions, value.valueType, conversion.ToType,
			value.config, target, names)
		if err != nil {
			return nil, nil, err
		}
		if conversion.ToType == graphValueTypeDate {
			if date, err := databasePropertyConversionMentionedDate(value); err != nil || date != nil {
				return date, nil, err
			}
		}
		converted, err := cellRules.Convert(databasePropertyConversionOwnWords(value))
		if err != nil {
			return nil, nil, err
		}
		options = cellRules.Options()
		if databasePropertyTextAlike(value.valueType, conversion.ToType) {
			// Nothing but a mention leaves no URL; a URL made text is linked.
			if databasePropertyConversionSameCell(converted, json.RawMessage(`""`)) {
				return nil, nil, nil
			}
			if conversion.ToType == graphValueTypeRichText {
				return converted, databasePropertyTextLinkSpans(converted), nil
			}
		}
		return converted, cellRules.Spans(value.value, converted), nil
	}
	letGo, err := databasePropertyConversionLetGo(app, turn, targetConfig)
	if err != nil {
		return nil, err
	}
	fromOf := func(cell databasePropertyConversionTurnCell) databasePropertyConversionStored {
		if from, found := turn.stored[cell.RowID]; found {
			return from
		}
		return databasePropertyConversionStored{valueType: conversion.FromType, value: json.RawMessage(cell.Value), spans: json.RawMessage(cell.Spans), config: fromConfig}
	}
	// A relation or people read what a cell names now (MentionedFrom), the
	// rows a turn's cells name found together.
	mentions := func(from databasePropertyConversionStored) bool {
		return rules.readsMentions(from.valueType) || relationElsewhere(conversion, from, targetConfig)
	}
	ids, titles := []string{}, []string{}
	for _, cell := range turn.cells() {
		if cell.original && mentions(fromOf(cell)) {
			mentioned, words, _ := rules.relationNames(json.RawMessage(cell.Value), json.RawMessage(cell.Spans))
			ids, titles = append(ids, mentioned...), append(titles, words...)
		}
	}
	if len(ids) > 0 || len(titles) > 0 {
		rules.knowRelationNames(ids, titles)
	}
	operations := []graphOperation{}
	turn.produced = map[string]json.RawMessage{}
	for _, cell := range turn.cells() {
		from := fromOf(cell)
		var value json.RawMessage
		var spans []graphTextSpan
		if mentions(from) {
			if cell.original {
				value, err = rules.MentionedFrom(json.RawMessage(cell.Value), json.RawMessage(cell.Spans))
			}
		} else if value, spans, err = read(from); err == nil {
			value, err = withoutDatabasePropertyConversionLetGo(value, letGo[cell.RowID])
		}
		if err == nil {
			// A name the database failed to read writes no value from it.
			err = namesFailed()
		}
		if err != nil {
			return nil, err
		}
		turn.produced[cell.RowID] = value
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
		row.Values = map[string]graphRowValue{conversion.PropertyID: {Type: conversion.ToType, Value: value, Spans: spans}}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertRow, Row: &row})
	}
	if _, hasOptions := databasePropertyConversionOptionTypes[conversion.ToType]; hasOptions {
		items := make([]any, 0, len(options))
		for _, option := range options {
			items = append(items, option)
		}
		targetConfig["options"] = items
	}
	config, err := json.Marshal(targetConfig)
	if err != nil {
		return nil, err
	}
	// The turn names the property only when its cells made it new options, or
	// it writes no cell: named as it was, the property listed the change as
	// one still converting cells, and every page reading the database read
	// its whole graph again after each turn (graphChangeParts).
	if len(operations) > 0 && string(config) == string(settings) {
		return operations, nil
	}
	property := graphOperation{Kind: graphOperationKindUpsertProperty, Property: &graphProperty{
		ID: conversion.PropertyID, DataSourceID: conversion.DataSourceID, Type: conversion.ToType,
		Name: stored.Name, Position: stored.Position, Config: config,
	}}
	return append([]graphOperation{property}, operations...), nil
}
