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
//     closed to them, by its kind alone; so is what an automation waits on.
//   - A view's filter, sort, color or grouping by one is not there, and the
//     view says it uses a property closed to them: it doesn't open for them.
//   - A formula that reads one names it by its ID, and says which it does
//     (formulaClosedReadsKey). A property of another database that doesn't
//     open to them is one too (settings_closed_tables.go).
//
// What they write back keeps all of it as it was (settings_as_written.go). A
// property that shows its name alone keeps its settings' words, as the
// property's own do.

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

// steps puts the steps of a button or an automation of a data source ("" for a
// button on a page) as they are shown, and says whether any is closed.
func (sight *settingsSight) steps(document map[string]any, dataSourceID string) (bool, error) {
	actions, _ := document["actions"].([]any)
	found := false
	for index, raw := range actions {
		step, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		closed, err := sight.stepClosed(step, dataSourceID)
		if err != nil {
			return found, err
		}
		if closed {
			actions[index], found = map[string]any{"id": step["id"], "type": step["type"], settingClosedKey: true}, true
		}
	}
	return found, nil
}

// rawSteps is steps for a document as it is kept.
func (sight *settingsSight) rawSteps(raw json.RawMessage, dataSourceID string) (json.RawMessage, error) {
	document := map[string]any{}
	if sight == nil || len(raw) == 0 || json.Unmarshal(raw, &document) != nil {
		return raw, nil
	}
	if closed, err := sight.steps(document, dataSourceID); err != nil || !closed {
		return raw, err
	}
	return json.Marshal(document)
}

func databaseFormulaQuoted(name string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(name, `\`, `\\`), `"`, `\"`) + `"`
}

// propertyConfig puts a property's settings as they are shown, and says
// whether they differ from those kept.
func (sight *settingsSight) propertyConfig(dataSourceID, propertyType string, config map[string]any) (bool, error) {
	if sight == nil {
		return false, nil
	}
	switch propertyType {
	case graphValueTypeButton:
		steps, _ := config[buttonPropertyStepsKey].(map[string]any)
		return sight.steps(steps, dataSourceID)
	case graphValueTypeFormula:
		closed := []string{}
		for _, key := range []string{"formula", "expression"} {
			expression := mapString(config, key)
			if expression == "" {
				continue
			}
			shown, reads, err := sight.formulaShown(expression, dataSourceID)
			if err != nil {
				return len(closed) > 0, err
			}
			if len(reads) > 0 {
				config[key], closed = shown, append(closed, reads...)
			}
		}
		if len(closed) == 0 {
			return false, nil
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
func (sight *settingsSight) rawPropertyConfig(dataSourceID, propertyType string, raw json.RawMessage) (json.RawMessage, error) {
	config := map[string]any{}
	if sight == nil || len(raw) == 0 {
		return raw, nil
	}
	if propertyType != graphValueTypeFormula && propertyType != graphValueTypeButton && propertyType != graphValueTypeRelation {
		return raw, nil
	}
	if json.Unmarshal(raw, &config) != nil {
		return raw, nil
	}
	if changed, err := sight.propertyConfig(dataSourceID, propertyType, config); err != nil || !changed {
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
			for _, key := range keys {
				if _, held := config[key]; held {
					delete(config, key)
					changed = true
				}
			}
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

// block puts a block's settings, a button's steps, as they are shown, and says
// whether any is closed.
func (sight *settingsSight) block(block map[string]any) (bool, error) {
	content, _ := block["content"].(map[string]any)
	steps, held := content[buttonBlockStepsKey].(map[string]any)
	if sight == nil || !held {
		return false, nil
	}
	return sight.steps(steps, "")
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

// rawBlock is block for a block's content as it is kept.
func (sight *settingsSight) rawBlock(blockType string, raw json.RawMessage) (json.RawMessage, error) {
	if sight == nil || blockType != graphBlockTypeButton {
		return raw, nil
	}
	content := map[string]any{}
	if json.Unmarshal(raw, &content) != nil {
		return raw, nil
	}
	if closed, err := sight.block(map[string]any{"content": content}); err != nil || !closed {
		return raw, err
	}
	return json.Marshal(content)
}

// withoutClosedSteps takes the steps closed to the reader out of a button's
// settings, and the document with the last of them.
func (sight *settingsSight) withoutClosedSteps(settings map[string]any, key, dataSourceID string) error {
	document, _ := settings[key].(map[string]any)
	if closed, err := sight.steps(document, dataSourceID); err != nil || !closed {
		return err
	}
	actions, _ := document["actions"].([]any)
	document["actions"] = slices.DeleteFunc(actions, func(raw any) bool {
		step, _ := raw.(map[string]any)
		return step[settingClosedKey] == true
	})
	if left, _ := document["actions"].([]any); len(left) == 0 {
		delete(settings, key)
	}
	return nil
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
	steps, err := sight.rawSteps(automation.ActionDocument, automation.DatabaseID)
	automation.ActionDocument = steps
	return err
}
