package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a step picks its pages by, and what an automation waits for, compare a
// property with a value, which is the property's type's: they change type
// with it too, by what a row holding that value becomes. "is Done" on a
// select made a text is "is "Done"", and "is not Done" stays that. Left as
// they were, a button that archived what isn't Done archived every page, an
// option's ID being no page's text.
//
// One the new type has no words for, "over 5" on a text, stays as it was
// written, marked to be chosen again (automationRuleAgain): a rule left out,
// or left without a value, would pick every page. A step holding one isn't
// run and an automation's doesn't come true. A property given its type back
// has it as it was.

// automationRuleAgain marks a rule to be chosen again.
const automationRuleAgain = "again"

// comparedRule is a rule on the property as a document holds it, or a group
// of rules on it alone.
type comparedRule struct {
	rule    map[string]any
	step    string
	trigger bool
	group   bool
	// chosen is one marked as chosen again (automationRuleChosen).
	chosen bool
}

// eachComparedRule gives the rules on the property in the steps of a button or
// an automation, or in an automation's trigger, to visit, which gives what stands in the place of
// one: a rule, a group of them, or nil to leave it.
func eachComparedRule(document any, propertyID string, visit func(comparedRule) (map[string]any, error)) error {
	names := func(one any) map[string]any {
		if rule, _ := one.(map[string]any); rule != nil && rule["propertyId"] == propertyID {
			return rule
		}
		return nil
	}
	var within func(filter map[string]any, step string) error
	within = func(filter map[string]any, step string) error {
		filters, _ := filter["filters"].([]any)
		groups, _ := filter["groups"].([]any)
		rules, nested, moved := make([]any, 0, len(filters)), make([]any, 0, len(groups)), false
		place := func(one any, made map[string]any, among *[]any) {
			switch _, several := made["filters"]; {
			case made == nil:
				*among = append(*among, one)
			case several:
				nested, moved = append(nested, made), true
			default:
				rules, moved = append(rules, made), moved || among == &nested
			}
		}
		for _, one := range filters {
			var made map[string]any
			if rule := names(one); rule != nil {
				var err error
				if made, err = visit(comparedRule{rule: rule, step: step}); err != nil {
					return err
				}
			}
			place(one, made, &rules)
		}
		for _, one := range groups {
			group, _ := one.(map[string]any)
			own, _ := group["filters"].([]any)
			below, _ := group["groups"].([]any)
			if len(own) > 0 && len(below) == 0 && !slices.ContainsFunc(own, func(one any) bool { return names(one) == nil }) {
				made, err := visit(comparedRule{rule: group, step: step, group: true})
				if err != nil {
					return err
				}
				if made != nil {
					place(one, made, &nested)
					continue
				}
			}
			if group != nil {
				if err := within(group, step); err != nil {
					return err
				}
			}
			nested = append(nested, one)
		}
		if len(rules) > 0 || filter["filters"] != nil {
			filter["filters"] = rules
		}
		if len(nested) > 0 || filter["groups"] != nil {
			filter["groups"] = nested
		}
		if moved {
			// The order they showed in went by their places.
			delete(filter, "order")
		}
		return nil
	}
	typed, _ := document.(map[string]any)
	// A button's block and its property hold its steps within their settings.
	for _, key := range []string{"buttonActionDocument", "button"} {
		if steps, _ := typed[key].(map[string]any); steps != nil {
			typed = steps
		}
	}
	conditions, _ := typed["conditions"].([]any)
	for index, one := range conditions {
		if rule := names(one); rule != nil {
			if made, err := visit(comparedRule{rule: rule, trigger: true}); err != nil {
				return err
			} else if made != nil {
				conditions[index] = made
			}
		}
	}
	actions, _ := typed["actions"].([]any)
	for _, one := range actions {
		action, _ := one.(map[string]any)
		target, _ := action["target"].(map[string]any)
		if filter, _ := target["filter"].(map[string]any); filter != nil {
			step, _ := action["id"].(string)
			if err := within(filter, step); err != nil {
				return err
			}
		}
	}
	return nil
}

// convertRules converts the rules on the property in a document, which it
// changes in place, and gives what to keep of them.
func (steps stepConversion) convertRules(app core.App, document any, carrier stepCarrier) ([]convertedPropertyValue, error) {
	conversion, kept := steps.history.conversion, []convertedPropertyValue{}
	err := eachComparedRule(document, conversion.PropertyID, func(at comparedRule) (map[string]any, error) {
		cell := fmt.Sprintf("!rule:%s:%s:", carrier.name, at.step)
		if at.rule[automationRuleAgain] == automationRuleChosen {
			at.rule, at.chosen = ruleUnmarked(at.rule), true
		}
		made, err := steps.ruleConverted(app, at, carrier, cell)
		if err != nil || made == nil {
			return nil, err
		}
		was, _ := json.Marshal(at.rule)
		is, _ := json.Marshal(made)
		cell += fmt.Sprint(len(kept) + 1)
		kept = append(kept, convertedPropertyValue{Cell: cell, turn: databasePropertyConversionTurn{
			conversion: conversion,
			originals:  []databasePropertyConversionCell{{RowID: cell, Type: conversion.FromType, Value: string(was)}},
			produced:   map[string]json.RawMessage{cell: is},
		}})
		return made, nil
	})
	return kept, err
}

// ruleConverted is what stands for a rule once its property changed type, nil
// for one that stays.
func (steps stepConversion) ruleConverted(app core.App, at comparedRule, carrier stepCarrier, cell string) (map[string]any, error) {
	conversion := steps.history.conversion
	written, err := json.Marshal(at.rule)
	if err != nil {
		return nil, nil
	}
	// What a change of type made of one: this change's is done, and an
	// earlier one's that the property goes back past is what it was.
	past := []struct {
		Value string `db:"value"`
		Own   bool   `db:"own"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[cell]].[[value]], [[conversion]].[[id]]={:id} AS [[own]] FROM {{leafen_database_property_conversions}} AS [[conversion]]
		JOIN {{leafen_database_property_conversion_cells}} AS [[cell]] ON [[cell]].[[conversion_id]]=[[conversion]].[[id]]
			AND [[cell]].[[row_id]]>='!rule:' AND [[cell]].[[row_id]]<'!rule;'
		WHERE [[conversion]].[[property_id]]={:propertyId} AND substr([[cell]].[[row_id]], 1, length({:cell}))={:cell}
			AND [[cell]].[[produced]]={:written} AND ([[conversion]].[[id]]={:id} OR [[conversion]].[[from_type]]={:toType})
		ORDER BY [[own]] DESC, [[conversion]].[[created_at]] DESC, [[conversion]].[[id]] DESC LIMIT 1`).
		Bind(dbx.Params{"id": conversion.ID, "propertyId": conversion.PropertyID, "cell": cell, "written": string(written), "toType": conversion.ToType}).
		All(&past); err != nil {
		return nil, err
	}
	if len(past) > 0 {
		was := map[string]any{}
		if past[0].Own || json.Unmarshal([]byte(past[0].Value), &was) != nil {
			return nil, nil
		}
		// A status taken back may have other groups than it had.
		if _, option := databasePropertyConversionOptionTypes[conversion.ToType]; option && was["filters"] == nil && !ruleValueUnset(was["value"]) &&
			was[automationRuleAgain] != true && !ruleFits(at.words(), was, conversion.ToType, steps.reader.target) {
			return nil, nil
		}
		return was, nil
	}
	if at.group {
		return nil, nil
	}
	words := at.words()
	operator, _ := at.rule["operator"].(string)
	if at.rule[automationRuleAgain] == true || operator == "" || operator == databaseAutomationTriggerOperatorCleared {
		return nil, nil
	}
	changes, age, err := steps.changesUnder(app, at, carrier, cell)
	if err != nil {
		return nil, err
	}
	if age != ruleWrittenBefore {
		if now, err := steps.ruleOfNow(app, words, at.rule, age); err != nil || now {
			return nil, err
		}
		if len(changes) == 0 {
			changes = []typeChange{steps.change()}
		}
	}
	if len(changes) == 0 || steps.untoldUntil > 0 && changes[0].at > steps.untoldUntil {
		return nil, nil
	}
	again := maps.Clone(at.rule)
	again[automationRuleAgain] = true
	if operator == "is_empty" || operator == "is_not_empty" {
		if slices.ContainsFunc(changes, func(change typeChange) bool { return !change.keepsWithin(words, operator, nil) }) {
			return again, nil
		}
		if steps.untoldUntil > 0 {
			return nil, nil
		}
		// Kept though it reads the same, so that it is known for the first
		// type's once that is given back.
		return maps.Clone(at.rule), nil
	}
	if _, relative := databaseQueryRelativeOperators[operator]; relative {
		return again, nil
	}
	if conversion.FromType == graphValueTypeCheckbox && at.rule["value"] == nil {
		// As it reads: a checkbox has no third value.
		at.rule = maps.Clone(at.rule)
		at.rule["value"] = false
	}
	if ruleValueUnset(at.rule["value"]) || !slices.ContainsFunc(changes, func(change typeChange) bool {
		return change.from != change.to && !databasePropertyTextAlike(change.from, change.to)
	}) {
		return nil, nil
	}
	// Of each type it is still written from before, the last of which it is
	// converted from.
	var compared []json.RawMessage
	for index, change := range changes {
		says := false
		if compared, says = ruleValues(words, operator, at.rule["value"], change.from, change.before); !says ||
			index < len(changes)-1 && !change.keepsWithin(words, operator, compared) {
			return again, nil
		}
	}
	// What isn't checked is what is not, whether a row says so or nothing.
	if checked, is := at.rule["value"].(bool); is && conversion.FromType == graphValueTypeCheckbox && operator == words.isNot {
		at.rule = maps.Clone(at.rule)
		at.rule["value"], at.rule["operator"], operator = !checked, words.is, words.is
		compared = []json.RawMessage{json.RawMessage(strconv.FormatBool(!checked))}
	}
	if !changes[len(changes)-1].keepsWithin(words, operator, compared) {
		return again, nil
	}
	values, err := steps.comparedConverted(app, compared, cell)
	if err != nil {
		return nil, err
	}
	if values == nil {
		return again, nil
	}
	if named, _ := at.rule["value"].([]any); len(named) == len(compared) && fmt.Sprint(values) == fmt.Sprint(compared) && !stepListTypes[conversion.FromType] && !stepListTypes[conversion.ToType] {
		// The same options, as a select's and a status's are.
		return nil, nil
	}
	made := rulesOf(words, at, operator == words.is || operator == words.holds, conversion, values)
	switch {
	case len(made) == 1:
		return made[0], nil
	case len(made) == 0 || at.trigger:
		// An automation waits for a property by one rule.
		return again, nil
	}
	conjunction := databaseQueryConjunctionAnd
	if operator == words.is || operator == words.holds {
		conjunction = databaseQueryConjunctionOr
	}
	several := make([]any, len(made))
	for index := range made {
		several[index] = made[index]
	}
	return map[string]any{"conjunction": conjunction, "filters": several, "groups": []any{}}, nil
}

// comparedConverted is what each value a rule compares with becomes, nil
// where one becomes nothing.
func (steps stepConversion) comparedConverted(app core.App, compared []json.RawMessage, cell string) ([]json.RawMessage, error) {
	held := make([]heldPropertyValue, len(compared))
	values := map[string]json.RawMessage{}
	for index, value := range compared {
		held[index] = heldPropertyValue{Cell: fmt.Sprintf("%svalue:%d", cell, index), Value: value}
		// One that is the new type's already comes back with none.
		values[held[index].Cell] = value
	}
	converted, err := convertHeldPropertyValues(app, steps.history, steps.reader, held, steps.settled)
	if err != nil {
		return nil, err
	}
	for _, one := range converted {
		if one.Value != nil && !steps.making && !steps.reader.settingsName(one.Value) {
			one.Value = nil
		}
		values[one.Cell] = one.Value
	}
	made := make([]json.RawMessage, len(held))
	for index, one := range held {
		value := values[one.Cell]
		if len(value) == 0 || string(value) == "null" || string(value) == `""` || string(value) == "[]" {
			return nil, nil
		}
		made[index] = value
	}
	return made, nil
}
