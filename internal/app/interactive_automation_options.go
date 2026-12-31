package app

import (
	"encoding/json"
	"slices"
)

// A select, a status and a multi-select hold options of their own property.
// What a run works out for one — a formula's words, a variable's, a value of
// the page that set it off — names them as people read them, so the option so
// named is what is set: letter for letter, for a name in another case or with
// a space beside it is another name, and none is made of one the property
// hasn't. A multi-select takes a text or a list of them, and of a list those it
// has; a select and a status, which hold one, the first of a list's it has. Before, the words themselves were kept in the cell, an option no one
// could see, in place of the one that stood there (2026-12-28).
//
// A value that names none of the property's options leaves the property as it
// is, a page a step adds without it. One that gives nothing, as empty() does,
// clears it, as with any other property.

// interactiveAutomationOptionTypes are the properties that hold options.
var interactiveAutomationOptionTypes = map[string]bool{
	graphValueTypeSelect: true, graphValueTypeStatus: true, graphValueTypeMultiSelect: true,
}

// interactiveAutomationOptions are the options of the properties a run's steps
// name, each property's read from its settings once however many rows a step sets.
type interactiveAutomationOptions struct {
	properties map[string]interactiveAutomationProperty
	read       map[string][]notionDatabaseRowPageOption
}

func (known *interactiveAutomationOptions) of(property interactiveAutomationProperty) []notionDatabaseRowPageOption {
	options, read := known.read[property.ID]
	if !read {
		config := struct {
			Options []notionDatabaseRowPageOption `json:"options"`
		}{}
		// dropped read: settings that don't read hold no option, as everywhere they are read
		_ = json.Unmarshal([]byte(property.Config), &config)
		if known.read == nil {
			known.read = map[string][]notionDatabaseRowPageOption{}
		}
		options = config.Options
		known.read[property.ID] = options
	}
	return options
}

// named is the ID of the property's option a value says, or "". Words say one
// by its name. A value written out in the step, or taken from the page that
// set off the run, says one by its ID; where the property has none of that ID,
// it is the name that counts: that of the option it is in the property it was
// taken from.
func (known *interactiveAutomationOptions) named(property interactiveAutomationProperty, expression interactiveAutomationValueExpression, said string) string {
	options := known.of(property)
	byID := func(option notionDatabaseRowPageOption) bool { return option.ID == said }
	name := said
	if expression.Kind == "literal" || expression.Kind == "trigger_property" {
		if slices.ContainsFunc(options, byID) {
			return said
		}
		taken := known.of(known.properties[expression.PropertyID])
		if at := slices.IndexFunc(taken, byID); at >= 0 {
			name = taken[at].Name
		}
	}
	if at := slices.IndexFunc(options, func(option notionDatabaseRowPageOption) bool { return option.Name == name }); at >= 0 {
		return options[at].ID
	}
	// A variable may hold what a cell does.
	if slices.ContainsFunc(options, byID) {
		return said
	}
	return ""
}

// optionsHeld is a value for a property that holds options, as its cell keeps
// them; any other value, and one for any other property, as it is. names is
// false where it says something and none of it is an option of the property's:
// then the property stays as it is.
func (known *interactiveAutomationOptions) optionsHeld(
	property interactiveAutomationProperty, expression interactiveAutomationValueExpression, value json.RawMessage,
) (held json.RawMessage, names bool) {
	if !interactiveAutomationOptionTypes[property.Type] {
		return value, true
	}
	var decoded any
	if json.Unmarshal(value, &decoded) != nil {
		return value, true
	}
	listed := property.Type == graphValueTypeMultiSelect
	items, list := decoded.([]any)
	if !list {
		if text, plain := interactiveAutomationOptionWords(decoded); !plain || text == "" {
			return value, true
		}
		items = []any{decoded}
	} else if !listed && expression.Kind == "literal" {
		return value, true // a step writes one option for them, never a list
	}
	said, options := false, []string{}
	for _, item := range items {
		text, plain := interactiveAutomationOptionWords(item)
		if plain && text == "" || item == nil {
			continue // what a formula gives for none, as a list's place past its end
		}
		said = true
		if !plain {
			continue
		}
		if option := known.named(property, expression, text); option != "" && !slices.Contains(options, option) {
			options = append(options, option)
		}
	}
	if said && len(options) == 0 {
		return nil, false
	}
	var kept any = options
	if !listed {
		kept = nil
		if len(options) > 0 {
			kept = options[0]
		}
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return value, true
	}
	return encoded, true
}

// interactiveAutomationOptionWords is the text a value is, rich text by what it
// shows, and whether it is one.
func interactiveAutomationOptionWords(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case map[string]any:
		if rich, ok := databaseFormulaStoredRichText(typed); ok {
			return rich.shown(), true
		}
	}
	return "", false
}

// leaveValue leaves a row's property as it is, its value naming none of the
// property's options, or no person — for whoever may set it. Anyone else is
// refused as for a value that does name one, which tells nothing of the
// options it has.
func (plan *interactiveAutomationPlan) leaveValue(
	property interactiveAutomationProperty, row *plannedInteractiveAutomationRow, value json.RawMessage,
) error {
	plan.leftAsIs = true
	if plan.formulas == nil {
		return nil
	}
	return refusePropertyAccessChanges(plan.formulas.app, plan.formulas.authorization.Workspace.PrincipalID, []graphOperation{{
		Kind: graphOperationKindUpsertRow, Row: &graphDatabaseRow{ID: row.ID, DataSourceID: row.DatabaseID,
			Values: map[string]graphRowValue{property.ID: {Type: property.Type, Value: value}}},
	}})
}

// unplanned takes a row back out of a run's plan where a step set nothing on
// it, so that the page isn't written, nor counted as edited.
func (plan *interactiveAutomationPlan) unplanned(row *plannedInteractiveAutomationRow) {
	if row != nil && !row.Insert && len(row.Values) == 0 {
		delete(plan.Rows, row.ID)
	}
}
