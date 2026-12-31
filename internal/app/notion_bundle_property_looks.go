package app

import (
	"encoding/json"
	"reflect"
	"slices"
)

// How a property's values look and act that Leafen's Notion API doesn't give,
// so a bundle's databases came under the pages of a workspace without: a date
// written 2026/12/01 there read 2026년 12월 1일 here, a number shown as a bar
// was a number, and a person property that notified no one notified everyone
// it named (2026-12-30). A run again gives a property what the bundle changed
// of it since, unless it was changed here.

var (
	notionBundleDateLooks   = []string{"dateFormat", "timeFormat"}
	notionBundleNumberLooks = []string{"decimalPlaces", "numberDisplay", "numberDisplayColor", "numberDivideBy", "numberShowValue"}
	// The API gives the format of a number alone.
	notionBundleComputedLooks = slices.Concat([]string{"numberFormat"}, notionBundleNumberLooks, notionBundleDateLooks)
)

// notionBundlePropertyLooks are those settings by the type that has them.
var notionBundlePropertyLooks = map[string][]string{
	graphValueTypeDate: notionBundleDateLooks, graphValueTypeCreatedTime: notionBundleDateLooks, graphValueTypeLastEditedTime: notionBundleDateLooks,
	graphValueTypeNumber: notionBundleNumberLooks, graphValueTypeFormula: notionBundleComputedLooks, graphValueTypeRollup: notionBundleComputedLooks,
	graphValueTypeURL:      {"showFullUrl"},
	graphValueTypePerson:   {"notify", "defaultCreator"},
	graphValueTypeRelation: {databaseRelationSymmetricKey},
}

// propertyLook puts in a moved property's settings (next) how the bundle's
// (staged) looks, and says whether that changed them.
func (mover *notionBundleMover) propertyLook(key, propertyType string, staged, next map[string]any) (bool, error) {
	keys := notionBundlePropertyLooks[propertyType]
	if len(keys) == 0 {
		return false, nil
	}
	version := notionBundleSettingVersion{ids: mover.names.ids, key: "property-look:" + key}
	last, err := version.last()
	if err != nil {
		return false, err
	}
	want, err := notionBundlePropertyLook(keys, staged)
	if err != nil {
		return false, err
	}
	stands, err := notionBundlePropertyLook(keys, next)
	if err != nil {
		return false, err
	}
	none := notionBundleSettingHash("{}")
	if last == "" && (want == none || stands != none) || last != "" && stands != last {
		return false, nil
	}
	changed := false
	for _, name := range keys {
		value, given := staged[name]
		if held, has := next[name]; given == has && reflect.DeepEqual(held, value) {
			continue
		}
		if changed = true; given {
			next[name] = value
		} else {
			delete(next, name)
		}
	}
	return changed, version.keep(want, mover.now)
}

func notionBundlePropertyLook(keys []string, config map[string]any) (string, error) {
	look := map[string]any{}
	for _, name := range keys {
		if value, given := config[name]; given {
			look[name] = value
		}
	}
	text, err := json.Marshal(look)
	return notionBundleSettingHash(string(text)), err
}
