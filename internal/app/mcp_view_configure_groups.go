package app

import (
	"maps"
	"slices"
	"strings"
)

// What a configure string says of a view's groups by an option or a status:
// their order, which hide, whether a board colors its columns and whether
// the groups show their counts, or a board's heads a calculation in their
// place (mcp_view_group_calculation.go) — as a person sets them on the screen
// (boardGroupSettings.tsx, DatabaseGroupMenu.tsx), and as an agent matches
// them to a Notion view whose API doesn't give them.

// mcpViewGroupingAfresh are what a view's grouping says beyond its property
// that another property's grouping starts without, as a person's pick does
// (regroupedViewConfig in viewLayoutDefaults.ts): its sort, its groups' order,
// hidden, shown and pinned, and how its numbers, dates and texts group. Its column
// colors, counts and week's first day stay.
var mcpViewGroupingAfresh = []string{
	"groupSort", "groupOrder", "hiddenGroups", "shownGroups", "pinnedGroups", "numberGroupBy", "numberGroupRange", "dateGroupBy", "textGroupBy",
}

// groupKeys are the keys of the groups a view's group by options or status
// has — or, by subGroupBy, a board's sub-groups, a status's by their options —
// by their names, and the group for no value's.
func (change *mcpViewConfigure) groupKeys(directive, by string) (map[string]string, string, error) {
	property, grouped := change.scope.byID[mcpString(change.config[by])]
	if !grouped {
		return nil, "", mcpInvalid("configure: %s needs the view grouped by an option or status property: GROUP BY it first", directive)
	}
	options := property.Options
	switch property.NativeType {
	case graphValueTypeStatus:
		if by == "groupBy" && change.config["groupByMode"] != "option" {
			options = property.Groups
		}
	case graphValueTypeSelect, graphValueTypeMultiSelect:
	default:
		return nil, "", mcpInvalid("configure: %s reads the groups of an option or status property; %q isn't one", directive, property.Name)
	}
	keys := map[string]string{}
	for _, option := range options {
		keys[option.Name] = option.ID
	}
	none := mcpBoardNoValueGroup
	if change.viewType != graphViewTypeBoard {
		none = mcpTableNoValueGroup
	}
	return keys, none, nil
}

// groupList reads quoted group names and NO VALUE, separated by commas, in
// parentheses or not; EMPTY is NO VALUE too.
func (change *mcpViewConfigure) groupList(words *mcpViewWords, directive, by string) ([]string, error) {
	keys, none, err := change.groupKeys(directive, by)
	if err != nil {
		return nil, err
	}
	listed, inside := []string{}, words.mark("(")
	for {
		key := ""
		if words.keyword("NO", "VALUE") || words.keyword("EMPTY") {
			key = none
		} else if name, ok := words.quoted(); !ok {
			return nil, change.unreadable(directive, directive+` "Group", "Group", NO VALUE`)
		} else if key, ok = keys[name]; !ok && (name == "NO VALUE" || name == "EMPTY") {
			// As fetch names it, in quotes.
			key = none
		} else if !ok {
			names := make([]string, 0, len(keys))
			for name := range keys {
				names = append(names, name)
			}
			slices.Sort(names)
			return nil, mcpInvalid("configure: the view has no group %q; it has %s and NO VALUE", name, strings.Join(names, ", "))
		}
		if !slices.Contains(listed, key) {
			listed = append(listed, key)
		}
		if words.mark(",") {
			continue
		}
		if inside && !words.mark(")") {
			return nil, change.unreadable(directive, directive+` ("Group", "Group", EMPTY)`)
		}
		return listed, nil
	}
}

// mcpViewGroupedBy names what a view groups by: its property and what makes
// one group of its values. The groups' order and the ones hidden are of these
// groups alone, and go with them.
func mcpViewGroupedBy(config map[string]any, by string) [3]any {
	if by != "groupBy" {
		return [3]any{config[by]}
	}
	return [3]any{config[by], config["groupByMode"] == "option", config["dateGroupBy"]}
}

// groupsNamed reads what may follow a GROUP BY or a SUB GROUP BY in the same
// directive: ORDER (…), its groups' order, those named first, and HIDE GROUPS
// (…), the groups hidden in place of those hidden before, or HIDE GROUPS NONE
// for none. Said of neither, what was kept of them stays while the view
// groups as before.
func (change *mcpViewConfigure) groupsNamed(words *mcpViewWords, by string, before [3]any) error {
	settings := change.config
	if by == "subGroupBy" {
		held, _ := settings["subGroup"].(map[string]any)
		settings = maps.Clone(held)
		if settings == nil {
			settings = map[string]any{}
		}
	}
	if by != "chartGroupBy" && before != mcpViewGroupedBy(change.config, by) {
		for _, key := range []string{"groupOrder", "hiddenGroups", "shownGroups", "pinnedGroups"} {
			delete(settings, key)
		}
	}
	for by != "chartGroupBy" {
		switch {
		case words.keyword("ORDER"):
			order, err := change.groupList(words, "ORDER", by)
			if err != nil {
				return err
			}
			settings["groupOrder"], settings["groupSort"] = groupsFirst(order, settings["groupOrder"]), "manual"
			continue
		case words.keyword("HIDE", "GROUPS", "NONE"):
			delete(settings, "hiddenGroups")
			continue
		case words.keyword("HIDE", "GROUPS"):
			hidden, err := change.groupList(words, "HIDE GROUPS", by)
			if err != nil {
				return err
			}
			settings["hiddenGroups"] = mcpAnyStrings(hidden)
			continue
		}
		break
	}
	if by == "subGroupBy" {
		delete(change.config, "subGroup")
		if len(settings) > 0 {
			change.config["subGroup"] = settings
		}
	}
	return nil
}

// groupsFirst is an order of groups with those named first, the others after
// in the order they had.
func groupsFirst(named []string, before any) []any {
	order := slices.Clone(named)
	for _, raw := range mcpAnySlice(before) {
		if key, ok := raw.(string); ok && !slices.Contains(order, key) {
			order = append(order, key)
		}
	}
	return mcpAnyStrings(order)
}

// groupSetting reads GROUPS (their order), HIDE GROUPS, SHOW GROUPS, COLOR
// COLUMNS, GROUP COUNTS, GROUP COUNTS 99+ and GROUP CALCULATION; it says
// whether the directive was one of them.
func (change *mcpViewConfigure) groupSetting(words *mcpViewWords) (bool, error) {
	config := change.config
	switch {
	case words.keyword("GROUPS"):
		order, err := change.groupList(words, "GROUPS", "groupBy")
		if err != nil {
			return true, err
		}
		config["groupOrder"], config["groupSort"] = groupsFirst(order, config["groupOrder"]), "manual"
	case words.keyword("HIDE", "GROUPS", "NONE"):
		delete(config, "hiddenGroups")
	case words.keyword("HIDE", "GROUPS"), words.keyword("SHOW", "GROUPS"):
		hide := strings.EqualFold(words.tokens[words.at-2].text, "HIDE")
		named, err := change.groupList(words, map[bool]string{true: "HIDE GROUPS", false: "SHOW GROUPS"}[hide], "groupBy")
		if err != nil {
			return true, err
		}
		hidden := []string{}
		for _, raw := range mcpAnySlice(config["hiddenGroups"]) {
			if key, ok := raw.(string); ok && !slices.Contains(named, key) {
				hidden = append(hidden, key)
			}
		}
		if hide {
			hidden = append(hidden, named...)
		}
		config["hiddenGroups"] = mcpAnyStrings(hidden)
	case words.keyword("COLOR", "COLUMNS"):
		if err := change.only("COLOR COLUMNS", graphViewTypeBoard); err != nil {
			return true, err
		}
		value, ok := words.oneOf("true", "false")
		if !ok {
			return true, change.unreadable("COLOR COLUMNS", "COLOR COLUMNS true or false")
		}
		delete(config, "boardColumnColors")
		if value == "false" {
			config["boardColumnColors"] = false
		}
	case words.keyword("GROUP", "COUNTS", "99+"):
		return true, change.groupCounts99Plus(words)
	case words.keyword("GROUP", "COUNTS"):
		value, ok := words.oneOf("true", "false")
		if !ok {
			return true, change.unreadable("GROUP COUNTS", "GROUP COUNTS true or false")
		}
		// A board shows its columns' counts until hidden; other views' groups
		// show theirs once asked. A board's calculation in their place goes
		// with them, shown again as the count, as the screen's does
		// (boardConfigWithGroupCounts).
		if change.viewType == graphViewTypeBoard {
			delete(config, "groupCountsHidden")
			delete(config, "hiddenGroupCounts")
			delete(config, "groupCalculation")
			if value == "false" {
				config["groupCountsHidden"] = true
			}
		} else {
			delete(config, "showGroupCounts")
			if value == "true" {
				config["showGroupCounts"] = true
			}
		}
	case words.keyword("GROUP", "CALCULATION"):
		return true, change.groupCalculation(words)
	default:
		return false, nil
	}
	return true, nil
}

func mcpString(value any) string {
	text, _ := value.(string)
	return text
}

func mcpAnySlice(value any) []any {
	items, _ := value.([]any)
	return items
}

func mcpAnyStrings(values []string) []any {
	items := make([]any, 0, len(values))
	for _, value := range values {
		items = append(items, value)
	}
	return items
}
