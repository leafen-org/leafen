package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A property written with the property as its writer last read it (base)
// changes only what the writer changed: its name, place and each setting
// changed since by someone else — another person, another tab, an agent, or
// while this writer was offline — stay. An option list (a select's or a
// status's options, a status's groups and the options each holds) merges by
// option: one added, renamed, recoloured or taken away on either side keeps
// that change. Where both changed the same thing the writer's goes, as a
// cell's value does, unless the writer's screen joins what two wrote (its
// base's joinsWords): then the write is refused, as a database's name is
// (content_graph_source_words.go), and the screen puts both's words together
// over the property as it stands (web/src/lib/settingsTogether.ts), a name, a
// description and the words of a button's steps among them, which the later
// write took away without a word. A write that changes the property's type, or
// one whose type changed meanwhile, is taken whole. A property written without
// a base, as before, is taken whole.

var errGraphPropertyWordsConflict = graphConflictError(errorCodeGraphRevisionConflict, "The property changed elsewhere. Try again.")

// mergeGraphPropertyBases resolves each property written with a base
// against the stored one, in a copy of the change; the base never goes on.
func mergeGraphPropertyBases(app core.App, ownerID string, operations []graphOperation) ([]graphOperation, error) {
	resolved := operations
	copied := false
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertProperty || operation.Property == nil || operation.Property.Base == nil {
			continue
		}
		property := *operation.Property
		base := *property.Base
		property.Base = nil
		stored, config := graphPropertyBase{}, ""
		err := app.DB().NewQuery(`SELECT [[type]], [[name]], [[position]], [[config]] FROM {{leafen_database_properties}}
			WHERE [[owner]] = {:owner} AND [[id]] = {:id}`).
			Bind(dbx.Params{"owner": ownerID, "id": property.ID}).Row(&stored.Type, &stored.Name, &stored.Position, &config)
		stored.Config = json.RawMessage(config)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, err
		case base.Type == property.Type && stored.Type == base.Type:
			if err := mergeGraphPropertyBase(&property, base, stored); err != nil {
				return nil, err
			}
		}
		if !copied {
			resolved, copied = append([]graphOperation(nil), operations...), true
		}
		resolved[index] = graphOperation{Kind: graphOperationKindUpsertProperty, Property: &property}
	}
	return resolved, nil
}

func mergeGraphPropertyBase(property *graphProperty, base, stored graphPropertyBase) error {
	merge := graphPropertyMerge{}
	property.Name = merge.value(base.Name, property.Name, stored.Name).(string)
	property.Position = merge.value(base.Position, property.Position, stored.Position).(string)
	configs := [3]any{}
	for index, raw := range []json.RawMessage{base.Config, property.Config, stored.Config} {
		configs[index] = map[string]any{}
		if len(bytes.TrimSpace(raw)) > 0 && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			if err := json.Unmarshal(raw, &configs[index]); err != nil {
				return graphContentRefused("Check the property settings.", "property.config and property.base.config are each a JSON object")
			}
		}
	}
	merged := merge.value(configs[0], configs[1], configs[2])
	if merge.met && base.JoinsWords {
		return errGraphPropertyWordsConflict
	}
	if read, _ := configs[0].(map[string]any); property.Type == graphValueTypeButton && read[databaseButtonLabelKey] != nil {
		if written, _ := merged.(map[string]any); written != nil && written[databaseButtonLabelKey] == nil {
			// A button's name its writer took away, not one the write leaves unsaid.
			written[databaseButtonLabelKey] = ""
		}
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	property.Config = encoded
	return nil
}

// graphPropertyMissing stands for a setting or option a side doesn't have.
type graphPropertyMissing struct{}

// graphPropertyMerge puts a writer's changes on a property as it is stored;
// met tells whether both changed one thing, the writer's taken.
type graphPropertyMerge struct{ met bool }

// value is what the writer's change (base to next) makes of the stored value:
// the stored one where the writer changed nothing, the writer's where only the
// writer changed it, and, where both changed it, settings and option lists
// merged by key and option, else the writer's.
func (merge *graphPropertyMerge) value(base, next, stored any) any {
	switch {
	case graphPropertyValuesEqual(base, next):
		return stored
	case graphPropertyValuesEqual(stored, base), graphPropertyValuesEqual(stored, next):
		return next
	}
	baseObject, baseIsObject := base.(map[string]any)
	nextObject, nextIsObject := next.(map[string]any)
	storedObject, storedIsObject := stored.(map[string]any)
	if baseIsObject && nextIsObject && storedIsObject {
		merged := map[string]any{}
		for _, values := range []map[string]any{baseObject, nextObject, storedObject} {
			for key := range values {
				if _, done := merged[key]; done {
					continue
				}
				value := merge.value(graphPropertyKey(baseObject, key), graphPropertyKey(nextObject, key), graphPropertyKey(storedObject, key))
				if _, missing := value.(graphPropertyMissing); !missing {
					merged[key] = value
				}
			}
		}
		return merged
	}
	baseList, baseIsList := base.([]any)
	nextList, nextIsList := next.([]any)
	storedList, storedIsList := stored.([]any)
	if baseIsList && nextIsList && storedIsList {
		if merged, keyed := merge.list(baseList, nextList, storedList); keyed {
			return merged
		}
	}
	merge.met = true
	return next
}

func graphPropertyKey(values map[string]any, key string) any {
	if value, found := values[key]; found {
		return value
	}
	return graphPropertyMissing{}
}

func graphPropertyValuesEqual(left, right any) bool {
	_, leftMissing := left.(graphPropertyMissing)
	_, rightMissing := right.(graphPropertyMissing)
	if leftMissing || rightMissing {
		return leftMissing && rightMissing
	}
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

// graphPropertyListKey names an item of an option list: an option or group
// by its ID, an option ID a group holds by itself.
func graphPropertyListKey(item any) (string, bool) {
	switch value := item.(type) {
	case string:
		return value, value != ""
	case map[string]any:
		id, named := value["id"].(string)
		return id, named && id != ""
	}
	return "", false
}

// list merges lists whose items each have a key: in the
// writer's order where the writer reordered them, else in the stored order;
// an item taken away on either side goes, one added on either side comes,
// and one both kept merges as a value does. Lists of other items, or with an
// item named twice, aren't keyed.
func (merge *graphPropertyMerge) list(base, next, stored []any) ([]any, bool) {
	keyed := func(list []any) (map[string]any, []string, bool) {
		items, order := map[string]any{}, make([]string, 0, len(list))
		for _, item := range list {
			key, ok := graphPropertyListKey(item)
			if _, twice := items[key]; !ok || twice {
				return nil, nil, false
			}
			items[key] = item
			order = append(order, key)
		}
		return items, order, true
	}
	baseItems, baseOrder, okBase := keyed(base)
	nextItems, nextOrder, okNext := keyed(next)
	storedItems, storedOrder, okStored := keyed(stored)
	if !okBase || !okNext || !okStored {
		return nil, false
	}
	common := func(order []string, other map[string]any) []string {
		kept := []string{}
		for _, key := range order {
			if _, found := other[key]; found {
				kept = append(kept, key)
			}
		}
		return kept
	}
	first := storedOrder
	if !graphPropertyValuesEqual(common(baseOrder, nextItems), common(nextOrder, baseItems)) {
		first = nextOrder
	}
	merged, placed := []any{}, map[string]bool{}
	for _, order := range [][]string{first, nextOrder, storedOrder} {
		for _, key := range order {
			if placed[key] {
				continue
			}
			placed[key] = true
			baseItem, inBase := baseItems[key]
			nextItem, inNext := nextItems[key]
			storedItem, inStored := storedItems[key]
			switch {
			case inBase && (!inNext || !inStored):
				continue
			case inNext && inStored:
				if !inBase {
					baseItem = graphPropertyMissing{}
				}
				merged = append(merged, merge.value(baseItem, nextItem, storedItem))
			case inNext:
				merged = append(merged, nextItem)
			default:
				merged = append(merged, storedItem)
			}
		}
	}
	return merged, true
}
