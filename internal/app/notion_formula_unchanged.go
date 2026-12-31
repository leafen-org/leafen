package app

import (
	"encoding/json"
	"strings"
)

// A formula a request writes just as it reads it is no change: it is kept as
// it is, unchecked, so what the public API or an agent's tool gives of a data
// source can be written back to it whole. The screen's editor saves formulas
// the check refuses — one read on after a property it names was deleted, one
// adding up what a rollup shows, one it names in red — and each of them would
// otherwise refuse a request that changes nothing of it.

//
// One they change goes on reading what is closed to them there, which they read
// by its ID (settings_closed_tables.go): the check takes that ID for what it
// can't tell the type of, and the formula is kept naming it as it did.

// storedFormulaText is the formula a property's settings keep.
func storedFormulaText(config map[string]any) string {
	if expression, _ := config["formula"].(string); strings.TrimSpace(expression) != "" {
		return expression
	}
	expression, _ := config["expression"].(string)
	return expression
}

// formulaUnchanged is the formula a property keeps where expression is that
// one as its settings hold it, or as writer reads it (shown, from the text
// their settings show); "" where it is another.
func (writer *notionFormulaWriter) formulaUnchanged(
	expression, dataSourceID string, stored notionFormulaCheckProperty, shown func(text string, byID bool) (string, error),
) (string, map[string]any, error) {
	config := map[string]any{}
	if normalizeNotionDatabaseRowPagePropertyType(stored.Type) != graphValueTypeFormula || json.Unmarshal([]byte(stored.Config), &config) != nil {
		return "", nil, nil
	}
	kept := storedFormulaText(config)
	if kept == "" || expression == "" {
		return "", nil, nil
	}
	text, _, err := writer.sight.formulaShown(keptFormula{text: kept, typed: formulaTypedNames(config)}, dataSourceID)
	if err != nil {
		return "", nil, err
	}
	if expression == text {
		return kept, config, nil
	}
	if shown == nil {
		return "", nil, nil
	}
	byID, _ := config[notionFormulaByIDKey].(bool)
	if text, err := shown(text, byID); err != nil || expression != text {
		return "", nil, err
	}
	return kept, config, nil
}

// holds lets a formula written in place of a stored one name what is closed to
// the writer as they read it there, by its ID.
func (writer *notionFormulaWriter) holds(dataSourceID string, stored notionFormulaCheckProperty) error {
	names, err := writer.sight.closedNames(keptFormulaOf(storedFormulaSettings(stored)), dataSourceID)
	if err != nil {
		return err
	}
	if writer.held == nil {
		writer.held = map[string]bool{}
	}
	for id := range names {
		writer.held[id] = true
	}
	return nil
}

// keptFormula is a formula as its property's settings keep it, with the names
// that told whoever typed them of no property (formula_typed_names.go).
type keptFormula struct {
	text  string
	typed typedNames
}

func keptFormulaOf(config map[string]any) keptFormula {
	return keptFormula{text: storedFormulaText(config), typed: formulaTypedNames(config)}
}

// storedFormulaSettings are the settings of a stored property, nil for one that
// isn't a formula.
func storedFormulaSettings(stored notionFormulaCheckProperty) map[string]any {
	config := map[string]any{}
	if normalizeNotionDatabaseRowPagePropertyType(stored.Type) != graphValueTypeFormula || json.Unmarshal([]byte(stored.Config), &config) != nil {
		return nil
	}
	return config
}

// nameHeldNotionFormulaReads names, in the formulas a request writes once they
// are checked, what is closed to the writer as the formulas they take the
// place of name it.
func nameHeldNotionFormulaReads(
	operations []graphOperation, dataSourceID string, stored []storedNotionDataSourceProperty, written map[string]bool, writer *notionFormulaWriter,
) error {
	if len(writer.held) == 0 {
		return nil
	}
	before := make(map[string]notionFormulaCheckProperty, len(stored))
	for _, property := range stored {
		before[property.ID] = notionFormulaCheckProperty{ID: property.ID, Type: property.Type, Config: property.Config}
	}
	for index := range operations {
		property := operations[index].Property
		config := map[string]any{}
		if operations[index].Kind != graphOperationKindUpsertProperty || property == nil || !written[property.ID] ||
			property.Type != graphValueTypeFormula || json.Unmarshal(property.Config, &config) != nil {
			continue
		}
		expression := storedFormulaText(config)
		formula := keptFormulaOf(storedFormulaSettings(before[property.ID]))
		kept, err := writer.sight.formulaKept(expression, formula.typed, formula, dataSourceID)
		if err != nil {
			return err
		}
		if kept == expression {
			continue
		}
		config["formula"] = kept
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		named := *property
		named.Config = encoded
		operations[index].Property = &named
	}
	return nil
}

// keepUnchangedNotionFormulas takes the formulas a request to the public API
// writes just as it reads them out of those it writes (written), each left as
// it is kept, how it reads back too (notionFormulaByIDKey).
func keepUnchangedNotionFormulas(
	operations []graphOperation, dataSourceID string, stored []storedNotionDataSourceProperty, written map[string]bool,
	writer *notionFormulaWriter, scope func() (notionFormulaScope, error),
) error {
	before := make(map[string]storedNotionDataSourceProperty, len(stored))
	for _, property := range stored {
		before[property.ID] = property
	}
	var names *notionFormulaScope
	shown := func(text string, byID bool) (string, error) {
		if names == nil {
			read, err := scope()
			if err != nil {
				return "", err
			}
			names = &read
		}
		return notionFormulaExpression(text, *names, byID), nil
	}
	for index := range operations {
		property := operations[index].Property
		if operations[index].Kind != graphOperationKindUpsertProperty || property == nil || !written[property.ID] {
			continue
		}
		was, existed := before[property.ID]
		config := map[string]any{}
		if !existed || json.Unmarshal(property.Config, &config) != nil {
			continue
		}
		request, pending := config[notionFormulaRequestField].(map[string]any)
		if !pending {
			continue
		}
		expression, _ := request["expression"].(string)
		checked := notionFormulaCheckProperty{ID: was.ID, Type: was.Type, Config: was.Config}
		kept, settings, err := writer.formulaUnchanged(expression, dataSourceID, checked, shown)
		if err != nil {
			return err
		}
		if kept == "" {
			if err := writer.holds(dataSourceID, checked); err != nil {
				return err
			}
			continue
		}
		delete(config, notionFormulaRequestField)
		config["formula"] = kept
		if byID, marked := settings[notionFormulaByIDKey]; marked {
			config[notionFormulaByIDKey] = byID
		}
		encoded, err := json.Marshal(config)
		if err != nil {
			return err
		}
		left := *property
		left.Config = encoded
		operations[index].Property = &left
		delete(written, property.ID)
	}
	return nil
}
