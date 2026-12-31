package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Settings as someone reads them under the properties' access rules: what
// names a property that shows them nothing, not even its name, tells its name
// or the words its values are compared with, so it goes without them.
//
//   - A step of a button or an automation that names one is there as a step
//     closed to them, by its kind alone; so is what an automation waits on, and
//     to someone who may not change it a step that sends something
//     (settings_sending_steps.go).
//   - A view's filter, sort, color or grouping by one is not there, and the
//     view says it uses a property closed to them: it doesn't open for them.
//   - A view's order of its rows is without the rows that don't open to them
//     (settings_row_order.go).
//   - A formula that reads one names it by its ID, and says which it does
//     (formulaClosedReadsKey). A property of another database that doesn't
//     open to them is one too (settings_closed_tables.go).
//
// A property that shows its name alone shows no option either
// (settings_options_shown.go), nor a view its groups. What they write back
// keeps all of it as it was (settings_as_written.go).

// settingClosedKey marks a step or a condition that is closed to its reader,
// and settingsUseClosedKey a view that uses a property closed to them.
const (
	settingClosedKey     = "closed"
	settingsUseClosedKey = "usesClosedProperty"
)

// viewGroupKeys are a view's settings that hold words of the values it groups
// by, by the setting that names the property.
var viewGroupKeys = map[string][]string{
	"groupBy":      {"hiddenGroups", "pinnedGroups", "groupOrder", "hiddenGroupCounts", "keptGroups", "collapsedGroups"},
	"subGroupBy":   {"subGroup"},
	"chartGroupBy": {"chartHiddenGroups", "chartGroupOrder"},
	"chartStackBy": {"chartHiddenStackGroups", "chartStackOrder"},
}

// viewRowKeys are the settings that choose and order a view's rows by the
// properties they name, and viewFormKey a form's own: it reads without the
// questions of a closed property, which it goes on asking whoever answers it.
var viewRowKeys = []string{"filters", "filterGroup", "quickFilters", "sorts"}

const viewFormKey = "leafenForm"

// viewPropertyKeys are the settings that name the property a view is drawn by,
// besides those it groups by.
var viewPropertyKeys = []string{"chartAggregateBy", "calendarBy", "timelineBy", "timelineEndBy", "mapBy"}

// steps puts the steps of a button or an automation standing at place as they
// are shown, and says whether any is closed.
func (sight *settingsSight) steps(document map[string]any, place stepsPlace) (bool, error) {
	actions, _ := document["actions"].([]any)
	found := false
	for index, raw := range actions {
		step, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		closed, err := sight.stepClosed(step, place.dataSourceID)
		if err != nil {
			return found, err
		}
		if closed {
			actions[index], found = map[string]any{"id": step["id"], "type": step["type"], settingClosedKey: true}, true
			continue
		}
		if !stepSends(step) {
			continue
		}
		if changes, err := sight.changesSteps(place); err != nil {
			return found, err
		} else if !changes {
			actions[index], found = stepWithoutEdit(step), true
		}
	}
	return found, nil
}

// rawSteps is steps for a document as it is kept.
func (sight *settingsSight) rawSteps(raw json.RawMessage, place stepsPlace) (json.RawMessage, error) {
	document := map[string]any{}
	if sight == nil || len(raw) == 0 || json.Unmarshal(raw, &document) != nil {
		return raw, nil
	}
	if closed, err := sight.steps(document, place); err != nil || !closed {
		return raw, err
	}
	return json.Marshal(document)
}

func databaseFormulaQuoted(name string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(name, `\`, `\\`), `"`, `\"`) + `"`
}

// propertyConfig puts a property's settings as they are shown, and says
// whether they differ from those kept.
func (sight *settingsSight) propertyConfig(dataSourceID, propertyID, propertyType string, config map[string]any) (bool, error) {
	if sight == nil {
		return false, nil
	}
	switch propertyType {
	case graphValueTypeSelect, graphValueTypeMultiSelect, graphValueTypeStatus:
		return sight.optionConfig(propertyID, config)
	case graphValueTypeButton:
		steps, _ := config[buttonPropertyStepsKey].(map[string]any)
		return sight.steps(steps, stepsPlace{dataSourceID: dataSourceID})
	case graphValueTypeFormula:
		closed, typed := []string{}, formulaTypedNames(config)
		_, changed := config[formulaTypedNamesKey]
		delete(config, formulaTypedNamesKey)
		for _, key := range []string{"formula", "expression"} {
			expression := mapString(config, key)
			if expression == "" {
				continue
			}
			shown, reads, err := sight.formulaShown(keptFormula{text: expression, typed: typed}, dataSourceID)
			if err != nil {
				return changed || len(closed) > 0, err
			}
			if len(reads) > 0 {
				config[key], closed = shown, append(closed, reads...)
			}
		}
		if len(closed) == 0 {
			return changed, nil
		}
		slices.Sort(closed)
		config[formulaClosedReadsKey] = slices.Compact(closed)
		withoutImportedSettings(config)
		return true, nil
	case graphValueTypeRelation:
		// A pair's other side is named here too.
		if _, named := config["reciprocalName"]; !named {
			return false, nil
		}
		closed, err := sight.pairClosed(config, dataSourceID)
		if err != nil || !closed {
			return false, err
		}
		delete(config, "reciprocalName")
		return true, nil
	}
	return false, nil
}

// rawPropertyConfig is propertyConfig for settings as they are kept.
func (sight *settingsSight) rawPropertyConfig(dataSourceID, propertyID, propertyType string, raw json.RawMessage) (json.RawMessage, error) {
	config := map[string]any{}
	if sight == nil || len(raw) == 0 {
		return raw, nil
	}
	if _, options := optionTypes[propertyType]; options {
		// Most have no rule: their settings go out as they are kept, unread.
		if seen, err := sight.optionsOf(propertyID); err != nil || seen.all {
			return raw, err
		}
	} else if propertyType != graphValueTypeFormula && propertyType != graphValueTypeButton && propertyType != graphValueTypeRelation {
		return raw, nil
	}
	if json.Unmarshal(raw, &config) != nil {
		return raw, nil
	}
	if changed, err := sight.propertyConfig(dataSourceID, propertyID, propertyType, config); err != nil || !changed {
		return raw, err
	}
	return json.Marshal(config)
}

// withoutImportedSettings takes out what an import kept of the settings as
// they came, which names properties as they were called there.
func withoutImportedSettings(config map[string]any) bool {
	kept := len(config)
	maps.DeleteFunc(config, func(key string, _ any) bool { return strings.HasPrefix(key, "notion") })
	return len(config) != kept
}

// viewConfig is a view's settings as they are shown, whether the view uses a
// property closed to the reader, and whether the settings differ from those
// kept, which are left as they are.
func (sight *settingsSight) viewConfig(dataSourceID string, kept map[string]any) (config map[string]any, uses, changed bool, err error) {
	if sight == nil {
		return kept, false, false, nil
	}
	config, uses, changed, err = sight.viewConfigByProperties(dataSourceID, kept)
	if err != nil {
		return kept, false, false, err
	}
	config, ordered, err := sight.rowOrderShown(dataSourceID, config)
	return config, uses, changed || ordered, err
}

// viewConfigByProperties is viewConfig by the properties' rules alone, the
// order of the view's rows as it is kept.
func (sight *settingsSight) viewConfigByProperties(dataSourceID string, kept map[string]any) (config map[string]any, uses, changed bool, err error) {
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return kept, false, false, err
	}
	config = maps.Clone(kept)
	closed := func(rule any) (bool, error) { return sight.closed(rule, dataSourceID, unnamed) }
	for key, value := range kept {
		var omitted bool
		switch rules := value.(type) {
		case []any:
			config[key], omitted, err = viewRulesShown(rules, closed)
		case map[string]any:
			if rules["conjunction"] != nil {
				config[key], omitted, err = viewFilterGroupShown(rules, closed)
			} else if key == viewFormKey {
				config[key], omitted, err = formShown(rules, closed)
			} else {
				if omitted, err = closed(rules); omitted {
					delete(config, key)
				}
			}
		}
		if err != nil {
			return kept, false, false, err
		}
		changed = changed || omitted
		uses = uses || omitted && slices.Contains(viewRowKeys, key)
	}
	for by, keys := range viewGroupKeys {
		is, err := sight.propertyClosed(mapString(kept, by), unnamed)
		if err != nil {
			return kept, false, false, err
		}
		if is {
			uses = true
		}
		// The groups by a property are its values, there for whoever sees them.
		seen, err := sight.optionsOf(mapString(kept, by))
		if err != nil {
			return kept, false, false, err
		}
		for _, key := range keys {
			value, held := config[key]
			if !held || seen.all {
				continue
			}
			if config[key] = seen.groupsShown(value); config[key] == nil {
				delete(config, key)
			}
			changed = true
		}
	}
	for _, by := range viewPropertyKeys {
		is, err := sight.propertyClosed(mapString(kept, by), unnamed)
		if err != nil {
			return kept, false, false, err
		}
		uses = uses || is
	}
	if hides, err := sight.values.hidesProperty(dataSourceID); err != nil {
		return kept, false, false, err
	} else if hides && withoutImportedSettings(config) {
		changed = true
	}
	return config, uses, changed, nil
}

// rawViewConfig is viewConfig for settings as they are kept.
func (sight *settingsSight) rawViewConfig(dataSourceID string, raw json.RawMessage) (config json.RawMessage, uses bool, err error) {
	kept := map[string]any{}
	if sight == nil || len(raw) == 0 || json.Unmarshal(raw, &kept) != nil {
		return raw, false, nil
	}
	shown, uses, changed, err := sight.viewConfig(dataSourceID, kept)
	if err != nil || !changed {
		return raw, uses, err
	}
	encoded, err := json.Marshal(shown)
	return encoded, uses, err
}

// viewRulesShown is a list of a view's rules — filters, filter groups, sorts,
// colors — without those that name a closed property.
func viewRulesShown(rules []any, closed func(any) (bool, error)) ([]any, bool, error) {
	shown, omitted := make([]any, 0, len(rules)), false
	for _, rule := range rules {
		if group, ok := rule.(map[string]any); ok {
			if _, isGroup := group["conjunction"]; isGroup {
				part, some, err := viewFilterGroupShown(group, closed)
				if err != nil {
					return nil, false, err
				}
				shown, omitted = append(shown, part), omitted || some
				continue
			}
		}
		is, err := closed(rule)
		if err != nil {
			return nil, false, err
		}
		if is {
			omitted = true
			continue
		}
		shown = append(shown, rule)
	}
	return shown, omitted, nil
}

// viewFilterGroupShown is a view's filter group without the filters by a
// closed property, those of the groups in it too; the groups stay in their
// places.
func viewFilterGroupShown(group map[string]any, closed func(any) (bool, error)) (map[string]any, bool, error) {
	filters, _ := group["filters"].([]any)
	groups, _ := group["groups"].([]any)
	shown, omitted, err := viewRulesShown(filters, closed)
	if err != nil {
		return nil, false, err
	}
	shownGroups, omittedGroups := make([]any, 0, len(groups)), false
	for _, raw := range groups {
		child, ok := raw.(map[string]any)
		if !ok {
			shownGroups = append(shownGroups, raw)
			continue
		}
		part, some, err := viewFilterGroupShown(child, closed)
		if err != nil {
			return nil, false, err
		}
		shownGroups, omittedGroups = append(shownGroups, part), omittedGroups || some
	}
	if !omitted && !omittedGroups {
		return group, false, nil
	}
	read := maps.Clone(group)
	read["filters"], read["groups"] = shown, shownGroups
	if order, ok := group["order"].([]any); ok && omitted {
		if read["order"], err = viewFilterOrderShown(order, filters, closed); err != nil {
			return nil, false, err
		}
	}
	return read, true, nil
}

// viewFilterOrderShown is a filter group's order, "filter" and "group" by
// turns, without the filters left out.
func viewFilterOrderShown(order, filters []any, closed func(any) (bool, error)) ([]any, error) {
	shown, at := make([]any, 0, len(order)), 0
	for _, term := range order {
		if term == "filter" {
			at++
			if at <= len(filters) {
				if is, err := closed(filters[at-1]); err != nil {
					return nil, err
				} else if is {
					continue
				}
			}
		}
		shown = append(shown, term)
	}
	return shown, nil
}

// block puts the settings of a block of the page pageID, a button's steps, as
// they are shown, and says whether any is closed.
func (sight *settingsSight) block(pageID string, block map[string]any) (bool, error) {
	content, _ := block["content"].(map[string]any)
	steps, held := content[buttonBlockStepsKey].(map[string]any)
	if sight == nil || !held {
		return false, nil
	}
	return sight.steps(steps, stepsPlace{pageID: pageID})
}

// view puts a view's settings as they are shown, and says where it uses a
// property closed to the reader.
func (sight *settingsSight) view(view map[string]any) error {
	kept, _ := view["config"].(map[string]any)
	if sight == nil || kept == nil {
		return nil
	}
	config, uses, _, err := sight.viewConfig(mapString(view, "dataSourceId"), kept)
	if err != nil {
		return err
	}
	view["config"] = config
	if uses {
		view[settingsUseClosedKey] = true
	}
	return nil
}

// rawBlock is block for the content of a block of a page as it is kept.
func (sight *settingsSight) rawBlock(pageID, blockType string, raw json.RawMessage) (json.RawMessage, error) {
	if sight == nil || blockType != graphBlockTypeButton {
		return raw, nil
	}
	content := map[string]any{}
	if json.Unmarshal(raw, &content) != nil {
		return raw, nil
	}
	if closed, err := sight.block(pageID, map[string]any{"content": content}); err != nil || !closed {
		return raw, err
	}
	return json.Marshal(content)
}

// withoutClosedSteps takes the steps closed to the reader out of a button's
// settings, and the document with the last of them, and says whether any was.
// One closed because they may not change it stays, with nothing set.
func (sight *settingsSight) withoutClosedSteps(settings map[string]any, key string, place stepsPlace) (bool, error) {
	document, _ := settings[key].(map[string]any)
	if closed, err := sight.steps(document, place); err != nil || !closed {
		return false, err
	}
	stepsUnsetWithoutEdit(document)
	actions, _ := document["actions"].([]any)
	document["actions"] = slices.DeleteFunc(actions, func(raw any) bool {
		step, _ := raw.(map[string]any)
		return step[settingClosedKey] == true
	})
	if left, _ := document["actions"].([]any); len(left) == 0 {
		delete(settings, key)
	}
	return true, nil
}

// automation puts an automation as it is shown.
func (sight *settingsSight) automation(automation *databaseAutomationDefinitionResponse) error {
	if sight == nil {
		return nil
	}
	conditions := slices.Clone(automation.Trigger.Conditions)
	for index, condition := range conditions {
		closed, err := sight.propertyClosed(condition.PropertyID, unnamed)
		if err != nil {
			return err
		}
		if closed {
			conditions[index] = databaseAutomationTriggerCondition{Type: condition.Type, Closed: true}
		}
	}
	automation.Trigger.Conditions = conditions
	steps, err := sight.rawSteps(automation.ActionDocument, stepsPlace{dataSourceID: automation.DatabaseID, automation: true})
	automation.ActionDocument = steps
	return err
}
