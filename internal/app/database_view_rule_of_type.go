package app

import (
	"regexp"
	"slices"
)

// A view's rule compares a property as its type does: a select with options,
// a multi-select with what it holds, a number with a number. Its property may
// become another type, by which "is Done" says nothing, and one type's option
// compared as another's words showed no page, or by "is not" every one. Such
// a rule isn't there: the view shows what its others leave, on its screen,
// through the API and to an agent alike. It stays as it was written, so it is
// there again once the property has its type back, and nothing goes over the
// views as a type changes. What both types say, "is empty" of any and
// "contains" of a text and a link, goes on.
//
// The screen reads its rules the same way (web/src/shared/database/queryRuleOfType.ts).

// databaseViewRuleThere is whether a view's rule is one its property has: a
// comparison of its type, with a value of its type, that names no option
// that is gone.
func databaseViewRuleThere(filter databaseQueryFilter, property storedDatabaseQueryProperty) bool {
	return databaseViewRuleOfType(filter, property) && !databaseViewRuleOfGoneOption(filter, property)
}

func databaseViewRuleOfType(filter databaseQueryFilter, property storedDatabaseQueryProperty) bool {
	value := databaseQueryRawValue(filter.Value)
	valueless := filter.Operator == "is_empty" || filter.Operator == "is_not_empty"
	if property.Type == "" || databaseQueryFilterAwaitsValue(filter) {
		// Its property isn't read here, or it waits for its value.
		return true
	}
	if !databaseQueryFilterOperatorAllowed(property.Type, filter.Operator) {
		return false
	}
	words, isWords := value.(string)
	_, isObject := value.(map[string]any)
	is := filter.Operator == "equals" || filter.Operator == "does_not_equal"
	holds := filter.Operator == "contains" || filter.Operator == "does_not_contain"
	_, relative := databaseQueryRelativeOperators[filter.Operator]
	switch property.Type {
	case graphValueTypeTitle, graphValueTypeRichText, graphValueTypeURL, graphValueTypeEmail, graphValueTypePhone:
		return valueless || isWords && slices.Contains(databaseViewTextComparisons, filter.Operator)
	case graphValueTypeFiles, graphValueTypePlace:
		return valueless
	case graphValueTypeNumber, graphValueTypeUniqueID:
		_, number := value.(float64)
		return valueless || number
	case graphValueTypeCheckbox:
		_, checked := value.(bool)
		return checked || words == "true" || words == "false"
	case graphValueTypeSelect, graphValueTypeStatus:
		return valueless || !isWords || databaseViewRuleNamesOption(property, words)
	case graphValueTypeMultiSelect:
		return valueless || holds && (!isWords || databaseViewRuleNamesOption(property, words))
	case graphValueTypePerson, graphValueTypeRelation, graphValueTypeCreatedBy, graphValueTypeLastEditedBy:
		// A name is no one's ID, and only a select "is" what it lists, but for
		// whoever reads it.
		return valueless || holds && (!isWords || databaseViewRuleNamesID.MatchString(words)) || is && isObject
	case graphValueTypeDate, graphValueTypeCreatedTime, graphValueTypeLastEditedTime:
		return valueless || relative || isObject || databaseQueryDateText(value)
	}
	return true
}

// databaseViewRuleNamesID tells an ID alone from a name.
var databaseViewRuleNamesID = regexp.MustCompile(`^([a-z0-9]{15}|[A-Za-z0-9_:.-]*[0-9_:-][A-Za-z0-9_:.-]*)$`)

// databaseViewTextComparisons compare a text with words, the numbers' and the
// days' an older server took beside them left out.
var databaseViewTextComparisons = []string{"equals", "does_not_equal", "contains", "does_not_contain", "starts_with", "ends_with"}

// databaseViewRuleNamesOption is whether words alone, where a rule lists what
// it names, are an option or a group, there or gone. A text's rule has its
// words so, whatever they say.
func databaseViewRuleNamesOption(property storedDatabaseQueryProperty, words string) bool {
	config := databaseQueryParsedPropertyConfig(property)
	if _, gone := config.goneName(words); gone {
		return true
	}
	folded := foldDatabaseNaturalText(words)
	return databaseQueryOptionTarget(property.Type, config, map[string]struct{}{}, func(id, name string) bool {
		return folded == foldDatabaseNaturalText(id) || folded == foldDatabaseNaturalText(name)
	})
}
