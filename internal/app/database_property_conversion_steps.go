package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The steps of a button and of an automation set values of properties, and a
// value written out in one is the property's type's: an option by its ID, a
// day, people. It changes type with its property as a row's value does
// (database_property_conversion_held.go). Before, it kept what it was: a
// button that set a select went on setting the text the select became to an
// option's ID, and one that set a date refused to run at all.
//
// A formula, a variable and a value of the page that sets off the run are
// worked out as it runs and stay as they are written; a run's own time and
// people, picked from a list, are named by a formula where a text takes them.
// A step that edits a page and is left with no value sets none: it asks for
// one, as a step just made does, and isn't run until it has it, for a value
// cleared was never what it said. A page a step adds is added without it.

// stepPropertyValue is a value steps set a property to, in the document that
// holds it.
type stepPropertyValue struct {
	heldPropertyValue
	expression map[string]any
	// edits is one set on a page that is there, not on one a step adds.
	edits bool
	// formula is one a run works out: only what it was made from by a change
	// of type before takes its place.
	formula bool
}

// stepPropertyValues are the values the steps in a document set a property
// to, but for those a run works out. carrier is what holds the document.
func stepPropertyValues(document any, carrier, propertyID, fromType string) []stepPropertyValue {
	values, count := []stepPropertyValue{}, map[string]int{}
	var walk func(value any, step string, edits bool)
	walk = func(value any, step string, edits bool) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				walk(item, step, edits)
			}
		case map[string]any:
			kind, _ := typed["type"].(string)
			if id, _ := typed["id"].(string); id != "" && kind != "" {
				step, edits = id, kind != interactiveAutomationActionAddPage
			}
			expression, set := typed["value"].(map[string]any)
			if named, _ := typed["propertyId"].(string); set && named == propertyID {
				count[step]++
				one := stepPropertyValue{expression: expression, edits: edits}
				one.Cell = fmt.Sprintf("!step:%s:%s:%d", carrier, step, count[step])
				if one.read(fromType) {
					values = append(values, one)
				}
			}
			for _, key := range slices.Sorted(maps.Keys(typed)) {
				walk(typed[key], step, edits)
			}
		}
	}
	walk(document, "", true)
	return values
}

// read gives a step's value as a row's cell of the type holds one, false for
// one a run works out.
func (one *stepPropertyValue) read(fromType string) bool {
	switch kind, _ := one.expression["kind"].(string); {
	case kind == "literal":
		return one.readWritten(fromType)
	case (kind == "execution_time" || kind == "execution_date") && fromType == graphValueTypeDate:
		one.Value, _ = json.Marshal("@" + kind)
		return true
	case kind == "formula" && fromType == graphValueTypeRichText:
		expression, _ := one.expression["expression"].(string)
		one.Value, one.formula = stepFormulaHeld(expression), true
		return true
	}
	return false
}

// stepFormulaHeld is a step's formula as its value is kept.
func stepFormulaHeld(expression string) json.RawMessage {
	encoded, _ := json.Marshal("=" + expression)
	return encoded
}

// readWritten reads a value written out in the step: nothing for one that
// clears the property, or never chosen.
func (one *stepPropertyValue) readWritten(fromType string) bool {
	value := one.expression["value"]
	if value == nil {
		return true
	}
	if mode, _ := one.expression["mode"].(string); mode == interactiveAutomationPeopleRemove || mode == interactiveAutomationPeopleToggle {
		// What takes out of a list says nothing of a value set.
		if one.expression["mode"] = mode; !stepListTypes[fromType] {
			return true
		}
	}
	if items, listed := value.([]any); listed {
		written := make([]any, 0, len(items))
		for _, item := range items {
			fields, named := item.(map[string]any)
			if !named {
				written = append(written, item)
			} else if source, _ := fields["source"].(string); heldValueMarkers["@"+source].of == fromType {
				written = append(written, "@"+source)
			} else if id, _ := fields["id"].(string); id != "" {
				written = append(written, id)
			}
		}
		value = written
	}
	// Words set to a number are the number they say (interactiveAutomationValueForType).
	if words, said := value.(string); said && fromType == graphValueTypeNumber {
		if number, reads := writtenNumber(words); reads {
			value = number
		}
	}
	one.Value, _ = json.Marshal(value)
	encoded, _ := json.Marshal(one.expression["spans"])
	spans := []interactiveAutomationMessageSpan{}
	if json.Unmarshal(encoded, &spans) == nil && len(spans) > 0 {
		one.Spans, _ = json.Marshal(stepSpansHeld(spans))
	}
	return true
}

// stepListTypes hold lists, which a step may add to and take from.
var stepListTypes = map[string]bool{graphValueTypeMultiSelect: true, graphValueTypePerson: true, graphValueTypeRelation: true}

// put writes what the property's new type makes of the value in its step,
// false where the step stays as it is.
func (one *stepPropertyValue) put(toType string, converted *convertedPropertyValue) bool {
	if one.formula && !converted.Back {
		return false
	}
	mode, _ := one.expression["mode"].(string)
	value := converted.Value
	if (mode == interactiveAutomationPeopleRemove || mode == interactiveAutomationPeopleToggle) && !stepListTypes[toType] {
		value = nil
	}
	for _, key := range []string{"value", "spans", "name", "propertyId", "expression"} {
		delete(one.expression, key)
	}
	one.expression["kind"] = "literal"
	markers, others := heldValueMarks(toType, value)
	formula := stepFormulaOf(converted.Spans)
	switch {
	case value == nil || string(value) == "null":
		if !one.edits {
			one.expression["value"] = nil
		}
	case toType == graphValueTypeDate && len(markers) > 0:
		one.expression["kind"] = strings.TrimPrefix(markers[0], "@")
	case len(markers) > 0:
		items := make([]any, 0, len(markers)+len(others))
		for _, marker := range markers {
			items = append(items, map[string]any{"source": strings.TrimPrefix(marker, "@")})
		}
		for _, other := range others {
			items = append(items, other)
		}
		one.expression["value"] = items
	case formula != "":
		one.expression["kind"], one.expression["expression"] = "formula", formula
		converted.turn.produced[converted.Cell] = stepFormulaHeld(formula)
	default:
		one.expression["value"] = value
		if len(converted.Spans) > 0 {
			one.expression["spans"] = stepSpansWritten(converted.Spans)
		}
	}
	return true
}

// stepFormulaOf is a text that names what a run gives, as the formula that
// says it, "" for a text that names none: names joined with words are a text
// with them mentioned.
func stepFormulaOf(spans []graphTextSpan) string {
	parts, words, names := []string{}, "", false
	say := func() {
		if words != "" {
			quoted, _ := json.Marshal(words)
			parts, words = append(parts, string(quoted)), ""
		}
	}
	for _, span := range spans {
		if span.Mention == graphTemplateMention {
			say()
			parts, names = append(parts, span.Template), true
			continue
		}
		words += span.Text
	}
	say()
	if !names {
		return ""
	}
	if len(parts) == 1 {
		parts = append(parts, `""`)
	}
	return strings.Join(parts, " + ")
}

// stepSpansHeld are a step's words with mentions as a cell's text keeps
// them: what a run gives stands as a template's mention does, by the name a
// formula calls it by.
func stepSpansHeld(spans []interactiveAutomationMessageSpan) []graphTextSpan {
	held := make([]graphTextSpan, 0, len(spans))
	for _, span := range spans {
		one := graphTextSpan{Text: span.Text, Mention: span.Mention, UserID: span.UserID, PageID: span.PageID, Date: span.Date, DateEnd: span.DateEnd,
			DateTimeZone: span.DateTimeZone, DateFormat: span.DateFormat, Bold: span.Bold, Italic: span.Italic, Underline: span.Underline,
			Strikethrough: span.Strikethrough, Code: span.Code, Link: span.Link}
		if span.Mention == "automation" {
			one.Mention, one.Template = graphTemplateMention, span.Automation
		}
		held = append(held, one)
	}
	return held
}

func stepSpansWritten(spans []graphTextSpan) []interactiveAutomationMessageSpan {
	written := make([]interactiveAutomationMessageSpan, 0, len(spans))
	for _, span := range spans {
		written = append(written, interactiveAutomationMessageSpan{Text: span.Text, Mention: span.Mention, UserID: span.UserID, PageID: span.PageID,
			Date: span.Date, DateEnd: span.DateEnd, DateTimeZone: span.DateTimeZone, DateFormat: span.DateFormat, Bold: span.Bold, Italic: span.Italic,
			Underline: span.Underline, Strikethrough: span.Strikethrough, Code: span.Code, Link: span.Link})
	}
	return written
}
