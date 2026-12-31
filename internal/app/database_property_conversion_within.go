package app

import (
	"encoding/json"
	"slices"
	"strings"
)

// A rule of a step says which pages it changes or archives, so once its
// property has another type it may take in fewer than it did and never one
// more: a button that archives what is Done archived every page once the
// select was a checkbox, none of them being checked. A rule that could is to
// be chosen again. Every type, every type it may become and every comparison
// is asked over rows in the gate's tests, not picked by hand.
//
// What a value becomes decides it. "Isn't x" goes on wherever x becomes
// something, a row that held x being what x became. "Is x" goes on only where
// nothing else becomes the same: text is read for a number, a day, an option
// or a person in many ways, and nothing says it as a checkbox. "Is empty" goes
// on where no value is lost, and "is not empty" where a type gives no value
// of its own.

// typeChange is a change of a property's type, with its settings before and
// after and when it was made.
type typeChange struct {
	from, to      string
	before, after map[string]any
	at            int64
}

// keepsWithin is whether a rule on the property, that compares it with the
// values given as a row held them before the change, takes in no page after it
// that it didn't before.
func (change typeChange) keepsWithin(words ruleWords, operator string, compared []json.RawMessage) bool {
	from, to := change.from, change.to
	_, fromText := databasePropertyConversionTextTypes[from]
	_, toText := databasePropertyConversionTextTypes[to]
	if fromText && toText {
		return true
	}
	if _, stored := databasePropertyConversionStoredTypes[to]; !stored || to == graphValueTypeCheckbox {
		return false
	}
	fromDefault, toDefault := mapString(change.before, "defaultOptionId"), mapString(change.after, "defaultOptionId")
	named := toText || to == graphValueTypeSelect || to == graphValueTypeMultiSelect
	switch operator {
	case "is_empty":
		switch from {
		case graphValueTypeCheckbox:
			return false
		case graphValueTypeDate, graphValueTypePerson, graphValueTypeRelation:
			return to == graphValueTypeRichText
		}
		return named && fromDefault == ""
	case "is_not_empty":
		return toDefault == "" && from != graphValueTypeCheckbox
	case words.isNot, words.lacks:
		switch {
		case from == graphValueTypeDate:
			// A day has no such comparison: it picked no page.
			return false
		case fromText:
			// Text is alike in any case; a person or a page isn't found so.
			return to == graphValueTypeSelect || to == graphValueTypeMultiSelect || to == graphValueTypeNumber
		case stepListTypes[from]:
			// Another type may keep one of several.
			return toText
		}
		return fromDefault == "" || !namesOption(compared, fromDefault)
	case words.is, words.holds:
		switch from {
		case graphValueTypeSelect, graphValueTypeStatus:
			return (named || to == graphValueTypeStatus) && toDefault == ""
		case graphValueTypeNumber, graphValueTypeCheckbox, graphValueTypeDate:
			return named
		case graphValueTypeMultiSelect:
			return to == graphValueTypeSelect || toText && !change.namesWithin(compared)
		}
	}
	return false
}

// namesOption is whether the values, as rows hold them, name an option.
func namesOption(compared []json.RawMessage, id string) bool {
	named, _ := json.Marshal(id)
	return slices.ContainsFunc(compared, func(value json.RawMessage) bool { return strings.Contains(string(value), string(named)) })
}

// namesWithin is whether another option's name holds the name of one of
// those compared, as "Redwood" does "Red": a text that has it isn't known to
// name that one.
func (change typeChange) namesWithin(compared []json.RawMessage) bool {
	names := map[string]string{}
	for _, one := range anyList(change.before["options"]) {
		option, _ := one.(map[string]any)
		names[mapString(option, "id")] = foldDatabaseNaturalText(mapString(option, "name"))
	}
	for id, name := range names {
		if !namesOption(compared, id) {
			continue
		}
		for other, longer := range names {
			if other != id && strings.Contains(longer, name) {
				return true
			}
		}
	}
	return false
}
