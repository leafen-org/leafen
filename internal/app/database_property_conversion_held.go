package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property's values are held outside its rows too, for the rows to come: by
// the database's templates (database_property_conversion_templates.go) and by
// the steps of buttons and automations that set it
// (database_property_conversion_steps.go). One held so changes type with its
// property by the rules a row's does, once for all, and what it was is kept
// with the conversion as a cell of no row, so a change back gives it back
// whole, but for a value given since.

// heldPropertyValue is a value of the property held outside its rows: what
// it is kept by with a conversion, and the value, none where empty.
type heldPropertyValue struct {
	Cell         string
	Value, Spans json.RawMessage
}

// convertedPropertyValue is what a conversion makes of one, none where nil,
// and what its text is made of. Back is a value the property had before,
// given back; turn is what is kept of it (keepDatabasePropertyConversionCells).
type convertedPropertyValue struct {
	Cell  string
	Value json.RawMessage
	Spans []graphTextSpan
	Back  bool
	turn  databasePropertyConversionTurn
}

// databasePropertyConversionOfRowSQL is true of a conversion's kept cell that
// is a row's. Every other stands before the rows' in their order, so none
// passes for the last row a conversion read (databasePropertyConversionReadTo).
func databasePropertyConversionOfRowSQL(rowID string) string {
	return `substr(` + rowID + `, 1, 1) != '!'`
}

// convertHeldPropertyValues is what a conversion makes of the values held for
// its property. A value the property's old type doesn't take is one left
// from a type it had before, by a server that didn't convert them: it is read
// as that type's where the conversions since then are kept, and isn't among
// the answer where they aren't. When settled, the conversion was made before
// now, so a value of its new type is one given since; an option of the new
// type's is either way. All are read before the first is written: what a
// property's record can't say leaves them as they were.
func convertHeldPropertyValues(
	app core.App, history databasePropertyConversionHistory, reader *databasePropertyConversionReader, held []heldPropertyValue, settled bool,
) ([]convertedPropertyValue, error) {
	conversion := history.conversion
	turn := databasePropertyConversionTurn{conversion: conversion, history: history}
	for _, value := range held {
		cell := databasePropertyConversionCell{RowID: value.Cell, Type: conversion.FromType}
		if len(value.Value) == 0 || string(value.Value) == "null" {
			turn.refilled = append(turn.refilled, cell)
			continue
		}
		cell.Value, cell.Spans = string(value.Value), string(value.Spans)
		turn.originals = append(turn.originals, cell)
	}
	if err := turn.readStored(app); err != nil {
		return nil, err
	}
	// None is on a relation's other side.
	turn.linked = nil
	_, toOption := databasePropertyConversionOptionTypes[conversion.ToType]
	originals := turn.originals[:0]
	for _, cell := range turn.originals {
		kept := turn.history.kept(cell.RowID)
		written, takes := turn.history.heldValueWritten(turn.stored[cell.RowID], kept)
		now := written
		if kept {
			// What it has back is not what it holds.
			now = databasePropertyConversionStored{valueType: conversion.FromType, value: json.RawMessage(cell.Value)}
		}
		if !takes || (settled || toOption) && heldValueFits(conversion.ToType, reader.target, now.value) && !heldLeftInText(now, conversion.ToType) {
			continue
		}
		if !kept {
			cell.Type, cell.Value = written.valueType, string(written.value)
		}
		turn.stored[cell.RowID] = written
		originals = append(originals, cell)
	}
	turn.originals = originals
	// One holding no value takes one back only where a change before kept it.
	turn.refilled = slices.DeleteFunc(turn.refilled, func(cell databasePropertyConversionCell) bool {
		return len(turn.stored[cell.RowID].value) == 0
	})
	converted := []convertedPropertyValue{}
	for _, cell := range turn.cells() {
		one := databasePropertyConversionTurn{conversion: conversion, history: history, stored: turn.stored}
		stored := turn.stored[cell.RowID]
		marked, is := reader.markedValue(stored)
		if is {
			stored.value = nil
			turn.stored[cell.RowID] = stored
		}
		if cell.original {
			one.originals = []databasePropertyConversionCell{cell.databasePropertyConversionCell}
		} else {
			one.refilled = []databasePropertyConversionCell{cell.databasePropertyConversionCell}
		}
		// A value nothing reads stays where it is held, and doesn't keep the
		// property from changing.
		if err := reader.read(app, &one); errors.Is(err, errNotionDatabaseRowPageProjectionInvalid) {
			continue
		} else if err != nil {
			return nil, err
		}
		if is {
			one.produced[cell.RowID], one.producedSpans[cell.RowID] = marked.value, marked.spans
		}
		converted = append(converted, convertedPropertyValue{
			Cell: cell.RowID, Value: one.produced[cell.RowID], Spans: one.producedSpans[cell.RowID],
			Back: stored.valueType == conversion.ToType, turn: one,
		})
	}
	return converted, nil
}

// kept is whether the newest conversion before this one that converted cells
// converted this one.
func (history databasePropertyConversionHistory) kept(rowID string) bool {
	for _, past := range history.past {
		if _, found := past.kept[rowID]; found || !past.inPlace && !past.alike {
			return found
		}
	}
	return false
}

// heldValueWritten is a held value with the type it was written as,
// false for one no type the property had takes: the type held says where the
// conversions before converted it (converted), else the one this conversion
// changes, or the one before it that takes it.
func (history databasePropertyConversionHistory) heldValueWritten(held databasePropertyConversionStored, converted bool) (databasePropertyConversionStored, bool) {
	as := func(valueType string, config map[string]any) (databasePropertyConversionStored, bool) {
		written := databasePropertyConversionStored{valueType: valueType, value: held.value, spans: held.spans, config: config}
		// As a row holds it: a day alone is a date that starts then.
		if value, err := normalizeGraphRowValue("value", valueType, held.value, nil); err == nil {
			written.value = value
		}
		return written, heldValueFits(valueType, config, held.value)
	}
	if converted {
		return as(held.valueType, held.config)
	}
	left, takesLeft := databasePropertyConversionStored{}, false
	for index := 0; index < len(history.past) && !takesLeft; index++ {
		left, takesLeft = as(history.past[index].conversion.FromType, history.past[index].config)
	}
	now, takes := as(history.conversion.FromType, history.own)
	if takes && !(takesLeft && heldLeftInText(left, now.valueType)) {
		return now, true
	}
	return left, takesLeft
}

// heldLeftInText is whether a value takes for words what isn't: any text is a
// text's value, the ID of an option left from when the property was a select
// and "today" from when it was a date among them.
func heldLeftInText(left databasePropertyConversionStored, valueType string) bool {
	if _, text := databasePropertyConversionTextTypes[valueType]; !text {
		return false
	}
	_, option := databasePropertyConversionOptionTypes[left.valueType]
	markers, _ := heldValueMarks(left.valueType, left.value)
	return option || len(markers) > 0
}

// heldValueFits is whether a held value is one of the type's: a value it
// takes when it is used too, and an option among the property's.
func heldValueFits(valueType string, config map[string]any, raw json.RawMessage) bool {
	if markers, others := heldValueMarks(valueType, raw); len(markers) > 0 && (len(others) == 0 || valueType != graphValueTypeDate) {
		return true
	}
	if _, err := normalizeGraphRowValue("value", valueType, raw, nil); err != nil {
		return false
	}
	if _, options := databasePropertyConversionOptionTypes[valueType]; !options {
		return true
	}
	ids := []string{""}
	if json.Unmarshal(raw, &ids) != nil && json.Unmarshal(raw, &ids[0]) != nil {
		return false
	}
	known := newDatabasePropertyConversionOptionSet(databasePropertyConversionOptions(config)).ids
	return !slices.ContainsFunc(ids, func(id string) bool { _, found := known[id]; return !found })
}

// heldValueMarkers are the values that take their own when they are used, a
// template's by whoever uses it, a step's as it runs: the type that holds
// each, and what stands for it in a text: a template's mention, or the name a
// step's formula calls it by (stepFormulaOf).
var heldValueMarkers = map[string]struct{ of, named string }{
	databaseTemplateValueToday:                         {graphValueTypeDate, graphTemplateMentionToday},
	databaseTemplateValueNow:                           {graphValueTypeDate, graphTemplateMentionNow},
	databaseTemplateValueMe:                            {graphValueTypePerson, graphTemplateMentionMe},
	"@execution_time":                                  {graphValueTypeDate, interactiveAutomationFormulaExecutionTimeName},
	"@execution_date":                                  {graphValueTypeDate, interactiveAutomationFormulaExecutionDateName},
	"@" + interactiveAutomationRecipientExecutionActor: {graphValueTypePerson, interactiveAutomationFormulaExecutionActorName},
	"@" + interactiveAutomationRecipientPageCreator:    {graphValueTypePerson, interactiveAutomationFormulaPageCreatorName},
	"@" + interactiveAutomationValueTriggerPage:        {graphValueTypeRelation, interactiveAutomationFormulaTriggerPageName},
}

// heldValueMarker is the value of the type that stands for what a text names
// so, "" for none.
func heldValueMarker(valueType, named string) string {
	for marker, meant := range heldValueMarkers {
		if meant.of == valueType && meant.named == named {
			return marker
		}
	}
	return ""
}

// heldValueMarks are the values taking their own when used among those a
// held value of the type is or lists, and its others.
func heldValueMarks(valueType string, raw json.RawMessage) (markers, others []string) {
	items := []string{}
	switch valueType {
	case graphValueTypeDate:
		var one string
		if json.Unmarshal(raw, &one) == nil {
			items = []string{one}
		}
	case graphValueTypePerson, graphValueTypeRelation:
		_ = json.Unmarshal(raw, &items)
	}
	for _, item := range items {
		if heldValueMarkers[item].of == valueType {
			markers = append(markers, item)
		} else {
			others = append(others, item)
		}
	}
	return markers, others
}

type heldMarkedValue struct {
	value json.RawMessage
	spans []graphTextSpan
}

// markedValue converts what takes its own value when it is used, "today",
// "me" or who runs a step, between a date, people or a relation and the text
// that names them; is is false for a value with none, which converts as a
// row's.
func (reader *databasePropertyConversionReader) markedValue(stored databasePropertyConversionStored) (value heldMarkedValue, is bool) {
	to := reader.conversion.ToType
	if stored.valueType == to {
		return value, false
	}
	if markers, others := heldValueMarks(stored.valueType, stored.value); len(markers) > 0 {
		if to != graphValueTypeRichText {
			return value, true
		}
		add := func(spans ...graphTextSpan) {
			if len(value.spans) > 0 && len(spans) > 0 {
				value.spans = append(value.spans, graphTextSpan{Text: ","})
			}
			value.spans = append(value.spans, spans...)
		}
		for _, marker := range markers {
			add(graphTextSpan{Text: marker, Mention: graphTemplateMention, Template: heldValueMarkers[marker].named})
		}
		if stored.valueType == graphValueTypePerson && len(others) > 0 {
			encoded, _ := json.Marshal(others)
			add(reader.from.personSpans(encoded)...)
		}
		value.value, _ = json.Marshal(spelledName(value.spans))
		return value, true
	}
	if to != graphValueTypeDate && to != graphValueTypePerson && to != graphValueTypeRelation {
		return value, false
	}
	listed := []string{}
	for _, span := range databasePropertyConversionSpans(stored.spans) {
		marker := heldValueMarker(to, span.Template)
		switch {
		case to == graphValueTypeDate && span.Mention == "date":
			return value, false
		case to == graphValueTypeDate && marker != "":
			value.value, _ = json.Marshal(marker)
			return value, true
		case marker != "":
			listed, is = append(listed, marker), true
		case to == graphValueTypePerson && span.Mention == "person" && reader.from.personName(span.UserID) != "":
			listed = append(listed, span.UserID)
		}
	}
	if is {
		slices.Sort(listed)
		value.value, _ = json.Marshal(slices.Compact(listed))
	}
	return value, is
}
