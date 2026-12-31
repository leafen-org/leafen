package app

import (
	"encoding/json"
	"fmt"
	"strings"
)

// A status filter names a whole group with "group_equals" and
// "group_does_not_equal" where the request asked for them
// (notionAPIReading.StatusGroups): each takes a group's name or a list of at
// least one, and "equals" and "does_not_equal" then name options alone. A
// request that didn't is read as before, a name no option has being a
// group's, and is told what to send when it names one of the two. A view or
// an automation keeps a group by its ID whichever way it was named, so what
// is stored has one meaning, and only a view read by a request that asked
// shows its groups under these operators.

// notionViewStatusFamily is the family of a status's conditions with its
// groups' among them.
const notionViewStatusFamily = "status"

// notionViewGroupConditions are a group's conditions, each with the one a
// view keeps it as.
var notionViewGroupConditions = map[string]string{"group_equals": "equals", "group_does_not_equal": "does_not_equal"}

// conditionFamily is the family of conditions a filter of a kind takes.
func (scope notionViewFilterScope) conditionFamily(kind string) string {
	if kind == "status" && scope.statusGroups {
		return notionViewStatusFamily
	}
	return notionViewConditionFamily(kind)
}

// statusGroupsUnasked refuses a status condition that names a group by an
// operator the request didn't ask for, saying what to send.
func (scope notionViewFilterScope) statusGroupsUnasked(kind string, raw json.RawMessage, path string) error {
	if kind != "status" || scope.statusGroups {
		return nil
	}
	conditions := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &conditions)
	for _, condition := range notionViewConditionLists["select"] {
		if _, named := conditions[condition.name]; named {
			return nil
		}
	}
	for _, name := range []string{"group_equals", "group_does_not_equal"} {
		if _, named := conditions[name]; named {
			return notionViewFilterInvalid("%s.%s filters by a status group, which this version takes with the header %s: %s.",
				path, name, notionBetaHeader, notionBetaNamed(notionStatusGroupsBeta))
		}
	}
	return nil
}

// notionViewGroupValues are the groups a condition names, a name or a list
// of at least one.
func notionViewGroupValues(raw json.RawMessage, path string) ([]any, error) {
	var single string
	if json.Unmarshal(raw, &single) == nil {
		return []any{single}, nil
	}
	many := []json.RawMessage{}
	if json.Unmarshal(raw, &many) != nil || len(many) == 0 {
		return nil, errNotionViewOptionShape
	}
	values := make([]any, 0, len(many))
	for index, item := range many {
		var name string
		if json.Unmarshal(item, &name) != nil {
			return nil, notionViewFilterInvalid("%s", notionBodyFault(
				fmt.Sprintf("%s[%d]", path, index), "a string", notionViewRefusedValue(item)))
		}
		values = append(values, name)
	}
	return values, nil
}

// nativeGroupValues are the groups a filter names, by their IDs. A name no
// group has is refused, but inside a rollup, where it is in no row as an
// option's is.
func (scope notionViewFilterScope) nativeGroupValues(property notionViewProperty, values []any) ([]any, error) {
	groups := property.Groups
	if property.Options == nil {
		groups = property.RolledGroups
	}
	ids := make([]any, 0, len(values))
	for _, value := range values {
		name, _ := value.(string)
		id, found := notionViewOptionNamed(groups, name)
		if !found && property.Options != nil && scope.refusesUnknownOptions {
			return nil, notionViewFilterInvalid("Property %q has no status group %q; its groups are %s.",
				property.Name, name, notionViewOptionNames(groups))
		}
		if !found && property.Options == nil {
			id = notionViewRolledNameAlone(groups, property.RolledOptions, name)
		} else if !found {
			id = name
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// notionViewNameAlone ends a name kept in a rollup's status filter that is
// neither an option's nor a group's by its own operator but would be read
// as the other's; nothing has a name ending so, and it is said without it.
const notionViewNameAlone = "\u2060"

// notionViewRolledNameAlone is the value a rollup's status filter keeps for a
// name under an operator that names only one of options and groups (named):
// the ID of the one it names as the app reads it, by its ID or its name in
// any case, and nothing's where only the others have it. A rollup's names
// aren't checked, so an unknown one is in no row, rather than refused.
func notionViewRolledNameAlone(named, others []notionViewOption, name string) string {
	if id, read := notionViewOptionRead(named, name); read {
		return id
	}
	if _, read := notionViewOptionRead(others, name); read {
		return name + notionViewNameAlone
	}
	return name
}

// notionViewOptionRead is the option or group the app reads a kept value as:
// by its ID or its name, in any case (databaseQueryOptionTargets).
func notionViewOptionRead(options []notionViewOption, name string) (string, bool) {
	folded := foldDatabaseNaturalText(name)
	for _, option := range options {
		if folded == foldDatabaseNaturalText(option.ID) || folded == foldDatabaseNaturalText(option.Name) {
			return option.ID, true
		}
	}
	return "", false
}

// notionViewOptionNames lists options' or groups' names as a refusal says them.
func notionViewOptionNames(options []notionViewOption) string {
	names := make([]string, 0, len(options))
	for _, option := range options {
		names = append(names, fmt.Sprintf("%q", option.Name))
	}
	return strings.Join(names, ", ")
}

// statusGroupNamed refuses an option's name that is only a group's, naming
// the operator that takes it, and for one of several names how the others
// stay beside it.
func (scope notionViewFilterScope) statusGroupNamed(property notionViewProperty, condition, name string, several bool) error {
	if _, group := notionViewOptionNamed(property.Groups, name); !group || !scope.statusGroups {
		return nil
	}
	others := ""
	switch {
	case !several:
	case scope.oneRule:
		others = " Keep the other names in \"" + condition + "\" beside it."
	case condition == "equals":
		others = " Keep the other names in a filter of their own, and put both in an \"or\"."
	default:
		others = " Keep the other names in a filter of their own, and put both in an \"and\"."
	}
	return notionViewFilterInvalid("Property %q has no status option %q: %q is one of its status groups, which { \"group_%s\": %q } filters by.%s",
		property.Name, name, name, condition, name, others)
}

// statusFilterParts are a stored status rule's groups and options as rules
// of their own, since each is named by an operator of its own: a rule alone
// when it holds only one of them, or the request didn't ask for the groups'.
// The second result says the first rule's values are groups.
func (scope notionViewFilterScope) statusFilterParts(filter databaseQueryFilter) ([]databaseQueryFilter, bool) {
	property := scope.byID[filter.PropertyID]
	options, groups := property.Options, property.Groups
	if property.RolledType == "status" {
		options, groups = property.RolledOptions, property.RolledGroups
	}
	whole := []databaseQueryFilter{filter}
	if !scope.statusGroups || len(groups) == 0 {
		return whole, false
	}
	named, grouped := []any{}, []any{}
	for _, kept := range databaseQueryValueStrings(databaseQueryRawValue(filter.Value)) {
		if group, isGroup := notionViewGroupKept(options, groups, kept); isGroup {
			grouped = append(grouped, group)
		} else {
			named = append(named, kept)
		}
	}
	if len(grouped) == 0 {
		return whole, false
	}
	parts := []databaseQueryFilter{filter, filter}
	parts[0].Value, _ = json.Marshal(grouped)
	if len(named) == 0 {
		return parts[:1], true
	}
	parts[1].Value, _ = json.Marshal(named)
	return parts, true
}

// notionViewGroupKept is the group a status rule's kept value is, by its ID,
// as the app reads it (databaseQueryOptionTargets): one kept by a group's
// name, as a rollup's rule or a program writes it, is that group too.
func notionViewGroupKept(options, groups []notionViewOption, kept string) (string, bool) {
	if name, alone := strings.CutSuffix(kept, notionViewNameAlone); alone {
		// Under a group's operator, a name only an option has.
		_, option := notionViewOptionRead(options, name)
		return kept, option
	}
	if notionViewHoldsOption(options, kept) {
		return "", false
	}
	if notionViewHoldsOption(groups, kept) {
		return kept, true
	}
	if _, option := notionViewOptionRead(options, kept); option {
		return "", false
	}
	return notionViewOptionRead(groups, kept)
}

func notionViewHoldsOption(options []notionViewOption, id string) bool {
	for _, option := range options {
		if option.ID == id {
			return true
		}
	}
	return false
}

// officialViewConditions projects one rule in the official format, as
// officialViewCondition does: a status rule that holds groups and options
// both as a compound of the two, or, where a compound can't say it — a quick
// filter, which holds one condition, or a rollup's every or none — as one
// condition with both operators. None for a rule its property's type hasn't.
func (scope notionViewFilterScope) officialViewConditions(filter databaseQueryFilter, compounds bool) any {
	if property := scope.byID[filter.PropertyID]; !databaseViewRuleOfType(filter, storedDatabaseQueryProperty{Type: property.NativeType, Config: property.Config}) {
		return nil
	}
	parts, grouped := scope.statusFilterParts(filter)
	first := scope.officialViewConditionNaming(parts[0], grouped)
	if len(parts) == 1 {
		return first
	}
	second := scope.officialViewConditionNaming(parts[1], false)
	groups, isCondition := first.(map[string]any)
	options, isAnother := second.(map[string]any)
	if !isCondition || !isAnother {
		return first
	}
	excludes := filter.Operator == "does_not_equal" || filter.Operator == "does_not_contain"
	switch {
	case !compounds, filter.RollupMatch == databaseRollupMatchEvery && !excludes, filter.RollupMatch == databaseRollupMatchNone && excludes,
		filter.RollupMatch == "" && excludes && scope.byID[filter.PropertyID].RolledType != "":
		return notionViewJoinedCondition(options, groups)
	case excludes, filter.RollupMatch == databaseRollupMatchNone:
		return map[string]any{"and": []any{options, groups}}
	}
	return map[string]any{"or": []any{options, groups}}
}

// notionViewJoinedCondition is one condition with the operators of both.
func notionViewJoinedCondition(left, right map[string]any) map[string]any {
	for key, value := range right {
		held, isObject := left[key].(map[string]any)
		added, isAnother := value.(map[string]any)
		if isObject && isAnother {
			left[key] = notionViewJoinedCondition(held, added)
			continue
		}
		left[key] = value
	}
	return left
}

// groupsBeside is the group's condition a request names in one status rule
// beside the options' of the same sense ("equals" and "group_equals"), as a
// rule that holds both is read back (notionViewJoinedCondition), and "" for
// a rule of one.
func (scope notionViewFilterScope) groupsBeside(form notionViewFilterForm, raw json.RawMessage) (string, json.RawMessage) {
	if form.family != notionViewStatusFamily || form.condition != "equals" && form.condition != "does_not_equal" {
		return "", nil
	}
	conditions := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &conditions)
	beside := "group_" + form.condition
	if groups := conditions[beside]; string(groups) != "null" {
		return beside, groups
	}
	return "", nil
}

// withGroupsBeside adds to a status rule the groups named beside its options.
func (scope notionViewFilterScope) withGroupsBeside(property notionViewProperty, form notionViewFilterForm, filter databaseQueryFilter) (databaseQueryFilter, error) {
	if form.groups == nil {
		return filter, nil
	}
	groups, err := scope.nativeViewCondition(property, form.family, form.groupsCondition, form.groups, form.path)
	if err != nil {
		return filter, err
	}
	values := []any{}
	for _, held := range []json.RawMessage{filter.Value, groups.Value} {
		for _, value := range databaseQueryValueStrings(databaseQueryRawValue(held)) {
			values = append(values, value)
		}
	}
	filter.Value, err = json.Marshal(values)
	return filter, err
}
