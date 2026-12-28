package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Settings written by someone some property is closed to. They read a view, a
// button and a formula without what names such a property (settings_as_shown.go),
// so what they write holds none of it: it is put back from what is kept, each
// where it was, and only what they changed changes. A step closed to them they
// may take away or move, whole; they can't change it, nor make a step that
// uses such a property, or reads one whose values they don't see, for someone
// else to press. A formula names a closed property by its ID to them, and
// what they write names it by that: it goes on naming it as it did.

// keepClosedSettings puts back, in the changes of views, properties and
// buttons a person makes, what is closed to them.
func keepClosedSettings(app core.App, principalID, pageID string, operations []graphOperation) ([]graphOperation, error) {
	if principalID == "" || !slices.ContainsFunc(operations, holdsSettings) {
		return operations, nil
	}
	sight := newSettingsSight(app, principalID)
	ruled, err := sight.hasRules()
	if err != nil || !ruled && !slices.ContainsFunc(operations, holdsOtherTablesNames) {
		return operations, err
	}
	sight.pageID = pageID
	kept := slices.Clone(operations)
	for index, operation := range operations {
		at := fmt.Sprintf("operations[%d]", index)
		switch {
		case operation.View != nil:
			view := *operation.View
			if view.Config, err = sight.keepView(view.ID, view.DataSourceID, nil, view.Config); err == nil {
				kept[index].View = &view
			}
		case operation.ViewUpdate != nil:
			update := *operation.ViewUpdate
			next, base := update.View.Config, update.Base.Config
			if update.View.Config, err = sight.keepView(update.View.ID, update.Base.DataSourceID, base, next); err != nil {
				break
			}
			if update.Base.Config, err = sight.keepView(update.View.ID, update.Base.DataSourceID, base, base); err == nil {
				kept[index].ViewUpdate = &update
			}
		case operation.Property != nil:
			property := *operation.Property
			if property.Config, err = sight.keepProperty(property, property.Config, at+".property.config"); err != nil {
				break
			}
			if property.Base != nil {
				base := *property.Base
				base.Config, err = sight.keepProperty(property, base.Config, at+".property.base.config")
				property.Base = &base
			}
			kept[index].Property = &property
		case operation.Block != nil && operation.Block.Type == graphBlockTypeButton:
			block := *operation.Block
			if block.Content, err = sight.keepButtonBlock(block.ID, block.Content, at+".block.content"); err != nil {
				break
			}
			if len(block.BaseContent) > 0 {
				block.BaseContent, err = sight.keepButtonBlock(block.ID, block.BaseContent, at+".block.baseContent")
			}
			kept[index].Block = &block
		}
		if err != nil {
			return nil, err
		}
	}
	return kept, nil
}

func holdsSettings(operation graphOperation) bool {
	return operation.View != nil || operation.ViewUpdate != nil || operation.Property != nil &&
		(operation.Property.Type == graphValueTypeButton || operation.Property.Type == graphValueTypeFormula || operation.Property.Type == graphValueTypeRelation) ||
		operation.Block != nil && operation.Block.Type == graphBlockTypeButton
}

// holdsOtherTablesNames is whether a change is of settings that may name the
// properties of another database, which closes them with no rule anywhere
// (settings_closed_tables.go): any but a view's.
func holdsOtherTablesNames(operation graphOperation) bool {
	return holdsSettings(operation) && operation.View == nil && operation.ViewUpdate == nil
}

// keepView is a view's settings as written with what is closed to the writer
// put back. A setting they left as they read it, in base where they say what
// they read, is as it is kept.
func (sight *settingsSight) keepView(viewID, dataSourceID string, base, written json.RawMessage) (json.RawMessage, error) {
	if ruled, err := sight.hasRules(); err != nil || !ruled {
		return written, err
	}
	stored, err := sight.storedSettings(`SELECT [[config]] FROM {{leafen_database_views}} WHERE [[id]] = {:id}`, viewID)
	if err == nil && stored == nil && dataSourceID != "" {
		var hides bool
		if hides, err = sight.values.hidesProperty(dataSourceID); err == nil && hides {
			stored, err = settingsBroughtBack(sight.values.app, sight.pageID, dataSourceID, viewID)
		}
	}
	if err != nil || stored == nil {
		return written, err
	}
	shown, _, changed, err := sight.viewConfig(dataSourceID, stored)
	if err != nil || !changed {
		return written, err
	}
	next := map[string]any{}
	if json.Unmarshal(written, &next) != nil {
		return written, nil
	}
	closed := func(rule any) bool {
		is, ruleErr := sight.closed(rule, dataSourceID, unnamed)
		if ruleErr != nil {
			err = ruleErr
		}
		return is
	}
	shownRead, nextRead := databaseViewConfigRead(shown), databaseViewConfigRead(next)
	left := map[string]any{}
	for key, value := range stored {
		if graphViewValuesEqual(graphViewMergeValue(shown, key), value) || graphViewValuesEqual(graphViewMergeValue(next, key), value) {
			continue
		}
		// Something of this setting is closed to them. The words of groups by a
		// property go with it, once it groups by another.
		if by := viewGroupedBy(key); by != "" && mapString(next, by) != mapString(stored, by) {
			continue
		}
		if graphViewValuesEqual(graphViewMergeValue(shownRead, key), graphViewMergeValue(nextRead, key)) {
			next[key] = value
			continue
		}
		switch kept := value.(type) {
		case map[string]any:
			if kept["conjunction"] != nil {
				group, _ := next[key].(map[string]any)
				next[key] = viewFilterGroupKept(group, kept, closed)
			} else if form, written := next[key].(map[string]any); written && key == viewFormKey {
				next[key] = formKept(form, kept, closed)
			}
		case []any:
			rules, listed := next[key].([]any)
			if !listed && (key == "filters" || key == "quickFilters") {
				left[key] = value
				continue
			}
			next[key] = viewRulesKept(rules, kept, closed)
		}
	}
	// Filters written as one group in place of a list keep the list's closed ones.
	for _, key := range []string{"filters", "quickFilters"} {
		rules, _ := left[key].([]any)
		if rules = viewRulesKept(nil, rules, closed); len(rules) == 0 {
			continue
		}
		group, _ := next["filterGroup"].(map[string]any)
		if group["conjunction"] == databaseQueryConjunctionOr {
			group = map[string]any{"conjunction": databaseQueryConjunctionAnd, "filters": []any{}, "groups": []any{group}}
		}
		next["filterGroup"] = viewFilterGroupKept(group, map[string]any{"conjunction": databaseQueryConjunctionAnd, "filters": rules}, closed)
	}
	if err != nil {
		return written, err
	}
	return json.Marshal(next)
}

// viewGroupedBy is the setting that names the property whose groups' words
// another holds, "" for one that holds none.
func viewGroupedBy(key string) string {
	for by, keys := range viewGroupKeys {
		if slices.Contains(keys, key) {
			return by
		}
	}
	return ""
}

// viewRulesKept are a view's rules as written with the closed ones of those
// kept put back in their places.
func viewRulesKept(written, kept []any, closed func(any) bool) []any {
	rules := slices.Clone(written)
	for index, rule := range kept {
		if group, ok := rule.(map[string]any); ok && group["conjunction"] != nil {
			if only := viewFilterGroupKept(nil, group, closed); viewFilterGroupHolds(only) && index >= len(rules) {
				rules = append(rules, only)
			} else if at, ok := ruleAt(rules, index); ok && viewFilterGroupHolds(only) {
				rules[index] = viewFilterGroupKept(at, group, closed)
			}
			continue
		}
		if !closed(rule) || slices.ContainsFunc(rules, func(one any) bool { return graphViewValuesEqual(one, rule) }) {
			continue
		}
		rules = slices.Insert(rules, min(index, len(rules)), rule)
	}
	return rules
}

func ruleAt(rules []any, index int) (map[string]any, bool) {
	if index >= len(rules) {
		return nil, false
	}
	group, ok := rules[index].(map[string]any)
	return group, ok && group["conjunction"] != nil
}

// viewFilterGroupKept is a filter group as written with the closed filters of
// the one kept put back, those of the groups in it in the group at the same
// place.
func viewFilterGroupKept(written, kept map[string]any, closed func(any) bool) map[string]any {
	group := maps.Clone(written)
	if group == nil {
		group = map[string]any{"conjunction": kept["conjunction"], "filters": []any{}, "groups": []any{}}
	}
	filters, _ := group["filters"].([]any)
	keptFilters, _ := kept["filters"].([]any)
	put := viewRulesKept(filters, keptFilters, closed)
	if order, ordered := group["order"].([]any); ordered {
		for range len(put) - len(filters) {
			order = append(slices.Clone(order), "filter")
		}
		group["order"] = order
	}
	group["filters"] = put
	groups, _ := group["groups"].([]any)
	groups = slices.Clone(groups)
	keptGroups, _ := kept["groups"].([]any)
	for index, raw := range keptGroups {
		child, _ := raw.(map[string]any)
		if only := viewFilterGroupKept(nil, child, closed); child == nil || !viewFilterGroupHolds(only) {
			continue
		} else if at, ok := ruleAt(groups, index); ok {
			groups[index] = viewFilterGroupKept(at, child, closed)
		} else {
			groups = append(groups, only)
			if order, ordered := group["order"].([]any); ordered {
				group["order"] = append(slices.Clone(order), "group")
			}
		}
	}
	if groups != nil {
		group["groups"] = groups
	}
	return group
}

func viewFilterGroupHolds(group map[string]any) bool {
	if filters, _ := group["filters"].([]any); len(filters) > 0 {
		return true
	}
	groups, _ := group["groups"].([]any)
	return slices.ContainsFunc(groups, func(raw any) bool {
		child, _ := raw.(map[string]any)
		return viewFilterGroupHolds(child)
	})
}

// keepProperty is a property's settings as written with what is closed to the
// writer put back.
func (sight *settingsSight) keepProperty(property graphProperty, written json.RawMessage, at string) (json.RawMessage, error) {
	stored, err := sight.storedSettings(`SELECT [[config]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`, property.ID)
	if err != nil {
		return written, err
	}
	next := map[string]any{}
	if json.Unmarshal(written, &next) != nil {
		return written, nil
	}
	if property.Type == graphValueTypeButton {
		return sight.keepSteps(next, stored, buttonPropertyStepsKey, property.DataSourceID, written, at)
	}
	shown := map[string]any{}
	if copied, err := settingObject(stored); err == nil {
		shown, _ = copied.(map[string]any)
	}
	_, told := next[formulaClosedReadsKey]
	delete(next, formulaClosedReadsKey)
	changed, err := sight.propertyConfig(property.DataSourceID, property.Type, shown)
	if err != nil {
		return written, err
	}
	// What a relation's old pair was called is no name for another's.
	if property.Type == graphValueTypeRelation && mapString(stored, "relatedPropertyId") != mapString(next, "relatedPropertyId") {
		return written, nil
	}
	if changed {
		for key, value := range stored {
			if graphViewValuesEqual(graphViewMergeValue(shown, key), graphViewMergeValue(next, key)) {
				next[key] = value
			}
		}
	}
	// One changed elsewhere goes on reading what is closed to them, as it named it.
	if expression := mapString(next, "formula"); property.Type == graphValueTypeFormula && expression != "" {
		kept, err := sight.formulaKept(expression, storedFormulaText(stored), property.DataSourceID)
		if err != nil {
			return written, err
		}
		next["formula"], changed = kept, changed || kept != expression
	}
	if !changed && !told {
		return written, nil
	}
	return json.Marshal(next)
}

// keepButtonBlock is a button block's content as written with the steps closed
// to the writer put back.
func (sight *settingsSight) keepButtonBlock(blockID string, written json.RawMessage, at string) (json.RawMessage, error) {
	stored, err := sight.storedSettings(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[type]] = 'button'`, blockID)
	if err != nil {
		return written, err
	}
	next := map[string]any{}
	if json.Unmarshal(written, &next) != nil {
		return written, nil
	}
	if stored == nil && stepsHoldClosed(next, buttonBlockStepsKey) {
		if stored, err = settingsBroughtBack(sight.values.app, sight.pageID, "", blockID); err != nil {
			return written, err
		}
	}
	return sight.keepSteps(next, stored, buttonBlockStepsKey, "", written, at)
}

// stepsHoldClosed is whether a button's settings hold a step closed to who
// read them.
func stepsHoldClosed(settings map[string]any, key string) bool {
	document, _ := settings[key].(map[string]any)
	actions, _ := document["actions"].([]any)
	return slices.ContainsFunc(actions, func(raw any) bool { step, _ := raw.(map[string]any); return step[settingClosedKey] == true })
}

// keepSteps puts back, in a button's settings as written, each step closed to
// the writer as it is kept, and refuses a step of theirs that uses a property
// whose values they don't see. A button made of one they read — pasted,
// duplicated — holds nothing in such a step's place, as a copy does
// (copy_closed_settings.go).
func (sight *settingsSight) keepSteps(
	next, stored map[string]any, key, dataSourceID string, written json.RawMessage, at string,
) (json.RawMessage, error) {
	holdsClosed := stepsHoldClosed(next, key)
	if ruled, err := sight.hasRules(); err != nil || !ruled && !holdsClosed {
		return written, err
	}
	document, _ := next[key].(map[string]any)
	actions, _ := document["actions"].([]any)
	if stored == nil && holdsClosed {
		copiedStepsWithoutClosed(document, key == buttonPropertyStepsKey)
		var err error
		if written, err = json.Marshal(next); err != nil {
			return nil, err
		}
	}
	keptDocument, _ := stored[key].(map[string]any)
	kept, _ := keptDocument["actions"].([]any)
	restored := false
	for index, raw := range actions {
		step, _ := raw.(map[string]any)
		if step == nil {
			continue
		}
		place := slices.IndexFunc(kept, func(one any) bool {
			keptStep, _ := one.(map[string]any)
			return step["id"] != nil && keptStep["id"] == step["id"]
		})
		if step[settingClosedKey] == true {
			if place < 0 {
				return nil, graphContentRefused("Check the button.", fmt.Sprintf(
					"%s.%s.actions[%d] is a step closed to this account that the button doesn't have: leave it out", at, key, index))
			}
			actions[index], restored = kept[place], true
			continue
		}
		if place >= 0 && graphViewValuesEqual(kept[place], raw) {
			continue
		}
		closed, err := sight.closed(step, dataSourceID, unseen)
		if err != nil {
			return nil, err
		}
		if closed {
			return nil, &graphRequestError{
				status: http.StatusForbidden, code: errorCodeGraphPropertyAccessDenied, message: "You can't use this property.",
				reason: fmt.Sprintf("%s.%s.actions[%d] uses a property this account can't see: someone with full access to the database can open the property to it", at, key, index),
			}
		}
	}
	if !restored {
		return written, nil
	}
	return json.Marshal(next)
}
