package app

import (
	"encoding/json"
	"reflect"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasePropertyConversionReader reads a conversion's cells as its rules
// make them of the property's new type, for whoever asks: the conversion's
// own turns, which write what it reads (databasePropertyConversionOperations),
// the type's change, which gathers the options its cells make
// (readDatabasePropertyConversionColumn), and a reading of a cell whose turn
// hasn't come (database_property_conversion_ahead.go). It writes nothing.
type databasePropertyConversionReader struct {
	conversion storedDatabasePropertyConversion
	// from are the rules from the type the property had, own that type's
	// settings and target those of the type it has now.
	from        *databasePropertyConversion
	own, target map[string]any
	names       databasePropertyConversionNames
	// namesFailed is the first read of names the database failed.
	namesFailed func() error
	// rules are those from each type a cell's value was written as, all
	// adding their options to made; named are the ones the property's settings
	// name before any cell is read.
	rules map[databasePropertyConversionWritten]*databasePropertyConversion
	made  *databasePropertyConversionOptionSet
	named map[string]struct{}
}

// databasePropertyConversionWritten is what a cell's value was written as: a
// type, with that type's settings then.
type databasePropertyConversionWritten struct {
	valueType string
	config    uintptr
}

func newDatabasePropertyConversionReader(
	app core.App, history databasePropertyConversionHistory, target map[string]any,
) (*databasePropertyConversionReader, error) {
	if target == nil {
		target = map[string]any{}
	}
	conversion := history.conversion
	names, namesFailed := databasePropertyConversionNamesIn(app, conversion.ActorID)
	from, err := databasePropertyConversionRulesFor(conversion.ListedOptions, conversion.FromType, conversion.ToType, history.own, target, names)
	if err != nil {
		return nil, err
	}
	from.numbers = conversion.numbers()
	return &databasePropertyConversionReader{
		conversion: conversion, from: from, own: history.own, target: target, names: names, namesFailed: namesFailed,
		rules: map[databasePropertyConversionWritten]*databasePropertyConversion{}, made: from.made,
		named: newDatabasePropertyConversionOptionSet(databasePropertyConversionOptions(target)).ids,
	}, nil
}

// rulesOf are the rules from what a cell's value was written as.
func (reader *databasePropertyConversionReader) rulesOf(value databasePropertyConversionStored) (*databasePropertyConversion, error) {
	written := databasePropertyConversionWritten{valueType: value.valueType, config: reflect.ValueOf(value.config).Pointer()}
	if rules := reader.rules[written]; rules != nil {
		return rules, nil
	}
	rules, err := databasePropertyConversionRulesFor(
		reader.conversion.ListedOptions, value.valueType, reader.conversion.ToType, value.config, reader.target, reader.names)
	if err != nil {
		return nil, err
	}
	// Between types with options, a target that names none takes the value's
	// own, unless the cells before it made some.
	if len(reader.made.items) == 0 {
		for _, option := range rules.made.items {
			reader.made.add(option)
		}
	}
	rules.made, rules.numbers = reader.made, reader.from.numbers
	reader.rules[written] = rules
	return rules, nil
}

// value is what the property's new type makes of the value a cell keeps
// through changes of type, read by the rules from the type it was written as.
func (reader *databasePropertyConversionReader) value(value databasePropertyConversionStored) (json.RawMessage, []graphTextSpan, error) {
	to, listed := reader.conversion.ToType, reader.conversion.ListedOptions
	if len(value.value) == 0 {
		return nil, nil, nil
	}
	if value.valueType == to && !listed {
		// Back in the type it was written as, a value is itself.
		if to != graphValueTypeRichText {
			return value.value, nil, nil
		}
		return value.value, databasePropertyConversionSpans(value.spans), nil
	}
	rules, err := reader.rulesOf(value)
	if err != nil {
		return nil, nil, err
	}
	if to == graphValueTypeDate {
		if date, err := databasePropertyConversionMentionedDate(value); err != nil || date != nil {
			return date, nil, err
		}
	}
	converted, err := rules.Convert(databasePropertyConversionOwnWords(value))
	if err != nil {
		return nil, nil, err
	}
	if databasePropertyTextAlike(value.valueType, to) {
		// Nothing but a mention leaves no URL; a URL made text is linked.
		if databasePropertyConversionSameCell(converted, json.RawMessage(`""`)) {
			return nil, nil, nil
		}
		if to == graphValueTypeRichText {
			return converted, databasePropertyTextLinkSpans(converted), nil
		}
	}
	return converted, rules.Spans(value.value, converted), nil
}

// read gives a turn what its cells become (produced and producedSpans).
func (reader *databasePropertyConversionReader) read(app core.App, turn *databasePropertyConversionTurn) error {
	letGo, err := databasePropertyConversionLetGo(app, turn, reader.target)
	if err != nil {
		return err
	}
	// A relation or people read what a cell names now (MentionedFrom), the
	// rows a turn's cells name found together.
	mentions := func(from databasePropertyConversionStored) bool {
		return reader.from.readsMentions(from.valueType) || relationElsewhere(reader.conversion, from, reader.target)
	}
	ids, titles := []string{}, []string{}
	for _, cell := range turn.cells() {
		if cell.original && mentions(turn.stored[cell.RowID]) {
			mentioned, words, _ := reader.from.relationNames(json.RawMessage(cell.Value), json.RawMessage(cell.Spans))
			ids, titles = append(ids, mentioned...), append(titles, words...)
		}
	}
	if len(ids) > 0 || len(titles) > 0 {
		reader.from.knowRelationNames(ids, titles)
	}
	turn.produced, turn.producedSpans = map[string]json.RawMessage{}, map[string][]graphTextSpan{}
	for _, cell := range turn.cells() {
		var value json.RawMessage
		var spans []graphTextSpan
		if from := turn.stored[cell.RowID]; mentions(from) {
			if cell.original {
				value, err = reader.from.MentionedFrom(json.RawMessage(cell.Value), json.RawMessage(cell.Spans))
			}
		} else if value, spans, err = reader.value(from); err == nil {
			value, err = withoutDatabasePropertyConversionLetGo(value, letGo[cell.RowID])
		}
		if err == nil {
			// A name the database failed to read writes no value from it.
			err = reader.namesFailed()
		}
		if err != nil {
			return err
		}
		turn.produced[cell.RowID], turn.producedSpans[cell.RowID] = value, spans
	}
	return nil
}

// settingsName is whether the property's settings name each option a value
// read ahead of its turn holds: a conversion recorded before its options were
// made with the type's change makes them as its turns come.
func (reader *databasePropertyConversionReader) settingsName(value json.RawMessage) bool {
	if _, hasOptions := databasePropertyConversionOptionTypes[reader.conversion.ToType]; !hasOptions {
		return true
	}
	ids := []string{""}
	if reader.conversion.ToType == graphValueTypeMultiSelect && json.Unmarshal(value, &ids) != nil ||
		reader.conversion.ToType != graphValueTypeMultiSelect && json.Unmarshal(value, &ids[0]) != nil {
		return false
	}
	for _, id := range ids {
		if _, named := reader.named[id]; !named {
			return false
		}
	}
	return true
}

// settingsMade is the property's settings with the options its cells made,
// nil where they made none.
func (reader *databasePropertyConversionReader) settingsMade() (json.RawMessage, error) {
	if _, hasOptions := databasePropertyConversionOptionTypes[reader.conversion.ToType]; !hasOptions || len(reader.made.items) == len(reader.named) {
		return nil, nil
	}
	config := make(map[string]any, len(reader.target)+1)
	for key, setting := range reader.target {
		config[key] = setting
	}
	config["options"] = reader.made.items
	return json.Marshal(config)
}
