package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
)

// The words a rule compares a property in, by the property's type: what a
// step's filter and an automation's trigger call each comparison, the values
// one names as a row holds them, and the rules that name others.

// ruleWords are how a step's filter and an automation's trigger say that a
// property is a value or isn't, and that a list or a text holds it or
// doesn't.
type ruleWords struct{ is, isNot, holds, lacks string }

var (
	stepRuleWords    = ruleWords{"equals", "does_not_equal", "contains", "does_not_contain"}
	triggerRuleWords = ruleWords{databaseAutomationTriggerOperatorIs, databaseAutomationTriggerOperatorIsNot,
		databaseAutomationTriggerOperatorContains, databaseAutomationTriggerOperatorDoesNotContain}
)

// ruleOrders compare a number, or a text's two ends, past being it or not.
var (
	ruleNumberOrders = []string{"greater_than", "less_than", "greater_or_equal", "less_or_equal", "greater_than_or_equal_to", "less_than_or_equal_to"}
	ruleTextEnds     = []string{"starts_with", "ends_with"}
)

// words are those the rule is written in.
func (at comparedRule) words() ruleWords {
	if at.trigger {
		return triggerRuleWords
	}
	return stepRuleWords
}

// ruleValueUnset is whether a rule has no value to compare with.
func ruleValueUnset(value any) bool {
	items, listed := value.([]any)
	return value == nil || value == "" || listed && len(items) == 0
}

// ruleValues are the values a rule says the property is, or isn't, each as a
// row holds it; says is false where it says something else, or one isn't the
// type's.
func ruleValues(words ruleWords, operator string, value any, valueType string, config map[string]any) (values []json.RawMessage, says bool) {
	_, option := databasePropertyConversionOptionTypes[valueType]
	if operator != words.is && operator != words.isNot && !((option || stepListTypes[valueType]) && (operator == words.holds || operator == words.lacks)) {
		return nil, false
	}
	items, listed := value.([]any)
	if !listed {
		if _, words := value.(string); words && stepListTypes[valueType] && !option {
			// Words, as a text is compared with.
			return nil, false
		}
		items = []any{value}
	} else if !option && !stepListTypes[valueType] && valueType != graphValueTypeCheckbox {
		return nil, false
	}
	if valueType == graphValueTypeStatus {
		items = statusRuleOptions(items, config)
	}
	for _, item := range items {
		if words, is := item.(string); is {
			switch {
			case stepListTypes[valueType]:
				item = []any{words}
			case valueType == graphValueTypeDate:
				item = map[string]any{"start": words}
			case valueType == graphValueTypeNumber:
				number, reads := writtenNumber(words)
				if !reads {
					return nil, false
				}
				item = number
			}
		}
		encoded, err := json.Marshal(item)
		if err != nil || !heldValueFits(valueType, config, encoded) {
			return nil, false
		}
		values = append(values, encoded)
	}
	return values, len(values) > 0
}

// statusRuleOptions names a status's group by the options in it.
func statusRuleOptions(items []any, config map[string]any) []any {
	within := map[any][]string{}
	groups, _ := config["statusGroups"].([]any)
	for _, one := range groups {
		if group, _ := one.(map[string]any); group != nil {
			within[group["id"]] = mapStrings(group, "optionIds")
		}
	}
	named := []any{}
	for _, item := range items {
		id, _ := item.(string)
		options, group := within[id]
		if !group {
			named = append(named, item)
		}
		for _, option := range options {
			named = append(named, option)
		}
	}
	return named
}

// ruleFits is whether a rule is one of the type's: a comparison it has, with
// a value of its own.
func ruleFits(words ruleWords, rule map[string]any, valueType string, config map[string]any) bool {
	operator, _ := rule["operator"].(string)
	value := rule["value"]
	if _, says := ruleValues(words, operator, value, valueType, config); says {
		return true
	}
	_, text := databasePropertyConversionTextTypes[valueType]
	_, isText := value.(string)
	switch {
	case text:
		return isText && (operator == words.holds || operator == words.lacks || slices.Contains(ruleTextEnds, operator))
	case valueType == graphValueTypeNumber:
		encoded, _ := json.Marshal(value)
		return slices.Contains(ruleNumberOrders, operator) && heldValueFits(valueType, config, encoded)
	case valueType == graphValueTypeDate:
		// Its days before, after and from today have words of their own.
		return operator != words.holds && operator != words.lacks && !slices.Contains(ruleNumberOrders, operator) && !slices.Contains(ruleTextEnds, operator)
	}
	return false
}

// rulesOf are the rules that say the property is, or isn't, one of the
// values its new type has.
func rulesOf(words ruleWords, at comparedRule, is bool, conversion storedDatabasePropertyConversion, values []json.RawMessage) []map[string]any {
	made := []map[string]any{}
	say := func(yes, no string, value any) {
		rule := maps.Clone(at.rule)
		delete(rule, "datePart")
		if rule["operator"], rule["value"] = no, value; is {
			rule["operator"] = yes
		}
		if !slices.ContainsFunc(made, func(one map[string]any) bool { return fmt.Sprint(one["value"]) == fmt.Sprint(value) }) {
			made = append(made, rule)
		}
	}
	_, option := databasePropertyConversionOptionTypes[conversion.ToType]
	if list := stepListTypes[conversion.ToType]; option || list {
		ids := []any{}
		for _, value := range values {
			one, several := "", []string{}
			if json.Unmarshal(value, &one) == nil {
				several = []string{one}
			} else if json.Unmarshal(value, &several) != nil {
				return nil
			}
			for _, id := range several {
				if !slices.Contains(ids, any(id)) {
					ids = append(ids, id)
				}
			}
		}
		if list {
			say(words.holds, words.lacks, ids)
		} else {
			say(words.is, words.isNot, ids)
		}
		return made
	}
	for _, encoded := range values {
		var value any
		if json.Unmarshal(encoded, &value) != nil {
			return nil
		}
		switch conversion.ToType {
		case graphValueTypeDate:
			day, _ := value.(map[string]any)["start"].(string)
			if at.trigger || len(day) < len("2006-01-02") {
				return nil
			}
			say(words.is, words.isNot, day[:len("2006-01-02")])
		case graphValueTypeCheckbox:
			checked := value == true
			if at.trigger {
				say(words.is, words.is, []any{checked == is})
			} else {
				say(words.is, words.isNot, checked)
			}
		case graphValueTypeNumber:
			say(words.is, words.isNot, value)
		default:
			if _, text := databasePropertyConversionTextTypes[conversion.ToType]; !text {
				return nil
			}
			// A list's text has its others beside each.
			if stepListTypes[conversion.FromType] {
				say(words.holds, words.lacks, value)
			} else {
				say(words.is, words.isNot, value)
			}
		}
	}
	return made
}
