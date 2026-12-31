package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A step whose filter compares a property by a value of a type it had before
// isn't run (database_property_conversion_conditions.go).

// errAutomationRuleAgain is a step refused so, which its button says apart
// from an action that lacks what it needs: nothing in it looks wrong.
var errAutomationRuleAgain = fmt.Errorf("%w: a rule to choose again", errInteractiveAutomationInvalid)

func ruleChosenAgainRefused(propertyID string) error {
	return refuse(errAutomationRuleAgain, "target.filter compares property %q by a value from before its type changed: choose it again, or write the rule with \"again\": false where it says what it should", propertyID)
}

// ruleToChooseAgain is the property of a rule in a filter that a change of
// its type left without words, "" for none.
func ruleToChooseAgain(filter json.RawMessage) string {
	if !strings.Contains(string(filter), `"`+automationRuleAgain+`"`) {
		return ""
	}
	read := struct {
		Filters []struct {
			PropertyID string `json:"propertyId"`
			Again      bool   `json:"again"`
		} `json:"filters"`
		Groups []json.RawMessage `json:"groups"`
	}{}
	if json.Unmarshal(filter, &read) != nil {
		return ""
	}
	for _, rule := range read.Filters {
		if rule.Again {
			return rule.PropertyID
		}
	}
	for _, group := range read.Groups {
		if propertyID := ruleToChooseAgain(group); propertyID != "" {
			return propertyID
		}
	}
	return ""
}

// ruleOfAnotherType is the property of a rule in a step's filter whose value
// its type has none of the kind of: an option's ID on a text, words on a
// checkbox or a person. It was left by a server that didn't convert it, whose
// change of type is no longer kept, and "is not Done" would take in every
// page, no text being an option's ID, or "is Done" every page not checked.
func ruleOfAnotherType(app core.App, group databaseQueryFilterGroup) (string, error) {
	rules := map[string][]databaseQueryFilter{}
	var within func(databaseQueryFilterGroup)
	within = func(group databaseQueryFilterGroup) {
		for _, rule := range group.Filters {
			if value := databaseQueryRawValue(rule.Value); !ruleValueUnset(value) {
				rules[rule.PropertyID] = append(rules[rule.PropertyID], rule)
			}
		}
		for _, one := range group.Groups {
			within(one)
		}
	}
	if within(group); len(rules) == 0 {
		return "", nil
	}
	properties := []struct {
		ID   string `db:"id"`
		Type string `db:"type"`
	}{}
	ids := slices.Sorted(maps.Keys(rules))
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", err
	}
	if err := queryAll(app.DB().NewQuery(`SELECT [[id]], [[type]] FROM {{leafen_database_properties}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
		ORDER BY [[id]]`).Bind(dbx.Params{"ids": string(encoded)}), &properties); err != nil {
		return "", err
	}
	for _, property := range properties {
		for _, rule := range rules[property.ID] {
			if fits, err := ruleValueOfType(app, databaseQueryRawValue(rule.Value), property.Type); err != nil || !fits {
				return property.ID, err
			}
		}
	}
	return "", nil
}

// ruleNamedID is an ID as accounts, rows and pages are given.
var ruleNamedID = regexp.MustCompile(`^([a-z0-9]{15}|[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)

// ruleValueOfType is whether a rule's value is one a property of the type is
// compared with.
func ruleValueOfType(app core.App, value any, propertyType string) (bool, error) {
	items, listed := value.([]any)
	words, isWords := value.(string)
	_, checked := value.(bool)
	_, object := value.(map[string]any)
	number := !listed && !isWords && !checked && !object
	switch propertyType {
	case graphValueTypeRichText, graphValueTypeURL, graphValueTypeEmail, graphValueTypePhone,
		graphValueTypeFiles, graphValueTypePlace, graphValueTypeUniqueID:
		return isWords || number, nil
	case graphValueTypeNumber:
		if isWords {
			_, err := strconv.ParseFloat(strings.TrimSpace(words), 64)
			return err == nil, nil
		}
		return number, nil
	case graphValueTypeCheckbox:
		return checked || words == "true" || words == "false", nil
	case graphValueTypeSelect, graphValueTypeStatus, graphValueTypeMultiSelect:
		return isWords || listed && !slices.ContainsFunc(items, func(item any) bool { _, named := item.(string); return !named }), nil
	case graphValueTypeDate, graphValueTypeCreatedTime, graphValueTypeLastEditedTime:
		return isWords || object, nil
	case graphValueTypePerson, graphValueTypeRelation, graphValueTypeCreatedBy, graphValueTypeLastEditedBy:
		if !isWords {
			return listed || object, nil
		}
		if ruleNamedID.MatchString(words) {
			// One who is gone is still named by it.
			return true, nil
		}
		known := false
		_, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{users}} WHERE [[id]]={:id}) OR EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[id]]={:id})
			OR EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]]={:id})`).Bind(dbx.Params{"id": words}), &known)
		return known, err
	}
	return true, nil
}
