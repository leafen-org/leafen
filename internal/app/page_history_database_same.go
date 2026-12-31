package app

import (
	"encoding/json"
	"reflect"
)

// Whether a database's source reads now as a version left it is one
// judgement, which the restore's preview asks to offer restoring the page's
// databases (pageHistoryDatabaseUnchanged), the restore asks to leave what
// already reads so (planPageHistoryDatabaseRestore) and a version's change
// cards ask to name what changed: its name and look, each property's type,
// name, place and settings, and each view's database, type, name, place and
// settings. What the server keeps on its own is not part of it: a property's
// former names, which a rename adds to and a restore's rename back adds to
// again, so a restored version would read changed after it, and be offered
// for restoring again, as long as the database keeps those names.

// pageHistoryDatabaseStatesSame is whether a source's state now reads as a
// version left it.
func pageHistoryDatabaseStatesSame(then, now pageHistoryDatabaseState) bool {
	if !pageHistorySameSource(then.Source, now.Source) ||
		len(then.Properties) != len(now.Properties) || len(then.Views) != len(now.Views) {
		return false
	}
	properties := make(map[string]pageHistoryDatabaseProperty, len(now.Properties))
	for _, property := range now.Properties {
		properties[property.ID] = property
	}
	for _, property := range then.Properties {
		current, found := properties[property.ID]
		if !found || !pageHistorySameProperty(property, current) {
			return false
		}
	}
	views := make(map[string]pageHistoryDatabaseView, len(now.Views))
	for _, view := range now.Views {
		views[view.ID] = view
	}
	for _, view := range then.Views {
		current, found := views[view.ID]
		if !found || !pageHistorySameView(view, current) {
			return false
		}
	}
	return true
}

// pageHistorySameSource compares a source's name and look as they show: a
// cover's position counts only with a cover.
func pageHistorySameSource(then, now *pageHistoryDatabaseSource) bool {
	return reflect.DeepEqual(pageHistoryComparableSource(then), pageHistoryComparableSource(now))
}

func pageHistorySameProperty(then, now pageHistoryDatabaseProperty) bool {
	return then.Type == now.Type && then.Name == now.Name && then.Position == now.Position &&
		pageHistorySamePropertyConfig(then, now)
}

func pageHistorySameView(then, now pageHistoryDatabaseView) bool {
	return then.ContainerID == now.ContainerID && then.Type == now.Type && then.Name == now.Name &&
		then.Position == now.Position && pageHistorySameJSON(string(then.Config), string(now.Config))
}

// pageHistorySamePropertyConfig compares two settings of a property apart
// from the former names, the databases a relation led to and who typed a
// formula's names, which the server keeps on its own, and a button's name that
// is its property's.
func pageHistorySamePropertyConfig(left, right pageHistoryDatabaseProperty) bool {
	var a, b map[string]any
	if json.Unmarshal(left.Config, &a) != nil || json.Unmarshal(right.Config, &b) != nil {
		return pageHistorySameJSON(string(left.Config), string(right.Config))
	}
	for name, config := range map[*string]map[string]any{&left.Name: a, &right.Name: b} {
		if databaseButtonGivenLabel(*name, config) == "" {
			delete(config, databaseButtonLabelKey)
		}
		delete(config, databaseButtonLabelGivenKey)
		delete(config, databasePropertyFormerNamesKey)
		delete(config, databaseRelationFormerTargetsKey)
		delete(config, formulaTypedNamesKey)
	}
	return len(a) == 0 && len(b) == 0 || reflect.DeepEqual(a, b)
}
