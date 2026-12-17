package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// evaluateInteractiveAutomationValue is what a step's value gives on this run;
// what it refuses names the value's own field (name, expression …), which
// whoever sets it places in the step.
func evaluateInteractiveAutomationValue(
	expression interactiveAutomationValueExpression,
	variables map[string]json.RawMessage,
	triggerValues map[string]json.RawMessage,
	executionTime time.Time,
	formulas *interactiveAutomationFormulas,
) (json.RawMessage, error) {
	switch expression.Kind {
	case "literal":
		if len(expression.Spans) > 0 {
			return formulas.resolveTextValue(expression.Spans, variables)
		}
		return append(json.RawMessage(nil), expression.Value...), nil
	case "variable":
		value, ok := variables[expression.Name]
		if !ok {
			return nil, automationRefused("name %q isn't a variable an earlier step sets", expression.Name)
		}
		return append(json.RawMessage(nil), value...), nil
	case "trigger_property":
		value, ok := triggerValues[expression.PropertyID]
		if !ok {
			return nil, automationNotFound("propertyId names a property the page that set off the run has no value of")
		}
		return append(json.RawMessage(nil), value...), nil
	case "execution_time":
		value, _ := json.Marshal(executionTime.Format(time.RFC3339Nano))
		return value, nil
	case "execution_date":
		// The day the run began, without a time: "자동 실행된 날짜".
		day := executionTime.UTC().Format("2006-01-02")
		if formulas != nil {
			day = formulas.executionDay()
		}
		value, _ := json.Marshal(day)
		return value, nil
	case "formula":
		return formulas.evaluate(expression.Expression, variables)
	default:
		return nil, automationUnsupported("kind %q isn't one a run works out", expression.Kind)
	}
}

// interactiveAutomationValueForType is the value an action sets as the graph
// saves it for the property's type: anything a cell of that type can hold
// (a checkbox's true, a status option, a date, people, ...), or null to
// clear it. Values the graph would refuse are refused before the run. An
// empty text — what a formula gives where it gives nothing, as
// if(done, now()) when not done — clears it. Words set to a number are read
// as a number line's words are ("12abc" 12, "5+5+1" 551, "abc" empty).
func interactiveAutomationValueForType(value json.RawMessage, propertyType string) (json.RawMessage, bool) {
	var stored map[string]any
	if json.Unmarshal(value, &stored) == nil {
		if rich, ok := databaseFormulaStoredRichText(stored); ok {
			value, _ = json.Marshal(rich.shown())
		}
	}
	var words string
	if propertyType == graphValueTypeNumber && json.Unmarshal(value, &words) == nil {
		value = graphRowValueCleared
		if number, ok := databasePropertyConversionNumber(words); ok {
			value, _ = json.Marshal(number)
		}
	}
	if _, clearable := graphClearableValueTypes[propertyType]; clearable && string(bytes.TrimSpace(value)) == `""` {
		value = graphRowValueCleared
	}
	normalized, err := normalizeGraphRowValue("", propertyType, value, nil)
	return normalized, err == nil
}

// interactiveAutomationCellForType is a value as the property's cell keeps
// it: rich text in a title or text cell is its text, its mentions and
// formatting beside it;
// elsewhere rich text is the text it shows.
func interactiveAutomationCellForType(property interactiveAutomationProperty, value json.RawMessage) (interactiveAutomationRowValue, bool) {
	cell := interactiveAutomationRowValue{PropertyID: property.ID, Type: property.Type}
	var stored map[string]any
	rich := databaseFormulaRichText(nil)
	if property.Type == graphValueTypeTitle || property.Type == graphValueTypeRichText {
		if json.Unmarshal(value, &stored) == nil {
			rich, _ = databaseFormulaStoredRichText(stored)
		}
	}
	if len(rich) == 0 {
		normalized, valid := interactiveAutomationValueForType(value, property.Type)
		cell.Value = string(normalized)
		return cell, valid
	}
	var spelled strings.Builder
	for _, span := range rich {
		spelled.WriteString(span.Text)
	}
	text, _ := json.Marshal(spelled.String())
	normalized, valid := interactiveAutomationValueForType(text, property.Type)
	if !valid {
		return cell, false
	}
	spans, err := normalizeGraphRowValueSpans(property.Type, normalized, rich)
	cell.Value, cell.Spans = string(normalized), spans
	return cell, err == nil
}
