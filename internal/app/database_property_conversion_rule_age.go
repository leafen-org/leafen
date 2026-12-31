package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of type is a rule's to follow only where the rule was written
// before it. "is empty" reads the same on a text and on the number it became,
// and one chosen since means the number: a button made for it is no older for
// its property having been a text once. When a rule was written is told by when
// what holds it was, by the button as its page's history has it at the change,
// and, once a page has had its turn, by what the turn kept of it.

// automationRuleChosen is the mark (automationRuleAgain) of a rule chosen for
// the type its property has now, though it reads as it did: false.
const automationRuleChosen = false

// stepCarrier is what holds steps: when it was made and last written, and
// the page and block of a button in one.
type stepCarrier struct {
	name             string
	created, written int64
	pageID, blockID  string
}

// ruleAge is whether a rule was written before a change of type.
type ruleAge int

const (
	ruleWrittenBefore ruleAge = iota
	ruleWrittenSince
	ruleAgeUntold
)

// ageOf is the age of a rule by a change made at a time.
func (carrier stepCarrier) ageOf(app core.App, at comparedRule, propertyID string, changed int64) (ruleAge, error) {
	switch {
	case carrier.written <= changed:
		return ruleWrittenBefore, nil
	case carrier.created > changed:
		return ruleWrittenSince, nil
	case carrier.blockID == "":
		return ruleAgeUntold, nil
	}
	content := ""
	if found, err := queryRow(app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_page_history_block_spans}}
		WHERE [[page_id]]={:pageId} AND [[block_id]]={:blockId} AND [[updated_at]]<={:changed} ORDER BY [[valid_from]] DESC LIMIT 1`).
		Bind(dbx.Params{"pageId": carrier.pageID, "blockId": carrier.blockID, "changed": changed}), &content); err != nil || !found {
		return ruleAgeUntold, err
	}
	document, decoded := stepDocument(content)
	if !decoded {
		return ruleAgeUntold, nil
	}
	age, said := ruleWrittenSince, ruleSaid(at.rule)
	err := eachComparedRule(document, propertyID, func(was comparedRule) (map[string]any, error) {
		if was.step == at.step && was.trigger == at.trigger && !was.group && ruleSaid(was.rule) == said &&
			(!at.chosen || was.rule[automationRuleAgain] == automationRuleChosen) {
			age = ruleWrittenBefore
		}
		return nil, nil
	})
	return age, err
}

// stepDocument reads what holds steps, its numbers as they are written.
func stepDocument(raw string) (document any, decoded bool) {
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	return document, decoder.Decode(&document) == nil
}

// ruleSaid is a rule without its mark, as a conversion keeps it.
func ruleSaid(rule map[string]any) string {
	encoded, _ := json.Marshal(ruleUnmarked(rule))
	return string(encoded)
}

func ruleUnmarked(rule map[string]any) map[string]any {
	if _, marked := rule[automationRuleAgain]; !marked {
		return rule
	}
	rule = maps.Clone(rule)
	delete(rule, automationRuleAgain)
	return rule
}

// changesUnder are the changes of type a rule is still written from before,
// the oldest first, and its age by the last of them, the conversion's own.
// None for one written before that is as its type has it again.
func (steps stepConversion) changesUnder(app core.App, at comparedRule, carrier stepCarrier, cell string) ([]typeChange, ruleAge, error) {
	history := steps.history
	conversion := history.conversion
	age, err := ruleWrittenBefore, error(nil)
	switch {
	case steps.making:
	case steps.turned && at.chosen:
		age = ruleWrittenSince
	case steps.turned:
		// Its page's turn converted what was written before; one that is again
		// what the turn found is from a screen that read the page before it.
		kept := false
		if _, err = queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_database_property_conversion_cells}}
			WHERE [[conversion_id]]={:id} AND substr([[row_id]], 1, length({:cell}))={:cell} AND [[value]]={:rule})`).
			Bind(dbx.Params{"id": conversion.ID, "cell": cell, "rule": ruleSaid(at.rule)}), &kept); err == nil && !kept {
			age = ruleWrittenSince
		}
	default:
		age, err = carrier.ageOf(app, at, conversion.PropertyID, conversion.CreatedAt)
	}
	if err != nil || age == ruleWrittenSince {
		return nil, age, err
	}
	changes := []typeChange{steps.change()}
	for _, past := range history.past {
		if age != ruleWrittenBefore {
			break
		}
		earlier, err := carrier.ageOf(app, at, conversion.PropertyID, past.conversion.CreatedAt)
		if err != nil {
			return nil, age, err
		}
		if earlier != ruleWrittenBefore {
			break
		}
		changes = append(changes, typeChange{from: past.conversion.FromType, to: past.conversion.ToType, before: past.config, after: past.next, at: past.conversion.CreatedAt})
	}
	slices.Reverse(changes)
	return changesNotTakenBack(changes), age, nil
}

// change is the conversion's own.
func (steps stepConversion) change() typeChange {
	conversion := steps.history.conversion
	return typeChange{from: conversion.FromType, to: conversion.ToType, before: steps.history.own, after: steps.reader.target, at: conversion.CreatedAt}
}

// changesNotTakenBack leaves out the changes a later one took back, whose
// values came back with the type.
func changesNotTakenBack(changes []typeChange) []typeChange {
	standing := []typeChange{}
	for _, change := range changes {
		back := slices.IndexFunc(standing, func(one typeChange) bool {
			return (one.from == change.to || databasePropertyTextAlike(one.from, change.to)) && change.at-one.at <= recoverableBlockTrashRetention.Milliseconds()
		})
		if back >= 0 {
			standing = standing[:back]
			continue
		}
		standing = append(standing, change)
	}
	return standing
}

// ruleOfNow is whether a rule not known to be from before the change is the
// new type's: one chosen since is, unless its value is none of the type's
// kind, and one that may be either only where the type has what it names.
func (steps stepConversion) ruleOfNow(app core.App, words ruleWords, rule map[string]any, age ruleAge) (bool, error) {
	conversion, value := steps.history.conversion, rule["value"]
	if operator, _ := rule["operator"].(string); operator == "is_empty" || operator == "is_not_empty" || ruleValueUnset(value) {
		return true, nil
	}
	if _, stored := databasePropertyConversionStoredTypes[conversion.ToType]; stored && age == ruleAgeUntold {
		return ruleFits(words, rule, conversion.ToType, steps.reader.target), nil
	}
	return ruleValueOfType(app, value, conversion.ToType)
}
