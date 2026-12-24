package app

import "encoding/json"

// A formula's people and pages set a person and a relation property as those
// picked by hand do: one, as an earlier step's added page, the page the run
// starts from or whoever set it off, or a flat list of them, as a related
// page's own relation. The cell keeps their IDs, each once. Before, a
// relation took none of them, a person property took a list alone and kept
// each with its name of that moment, and pages went into a person property
// (2026-12-23). A variable that holds what a formula gave is read the same.

// interactiveAutomationReferenceKinds is what a formula calls the things a
// property's cell names.
var interactiveAutomationReferenceKinds = map[string]string{graphValueTypePerson: "person", graphValueTypeRelation: "page"}

// interactiveAutomationReferencesHeld is a value for a property that names
// people or pages, what a formula gave of them named by ID, and whether the
// property holds such a value; any other value, and one for any other
// property, as it is.
func interactiveAutomationReferencesHeld(propertyType string, value json.RawMessage) (json.RawMessage, bool) {
	kind := interactiveAutomationReferenceKinds[propertyType]
	if kind == "" {
		return value, true
	}
	var decoded any
	if json.Unmarshal(value, &decoded) != nil {
		return value, true
	}
	items, listed := decoded.([]any)
	if !listed {
		if _, reference := interactiveAutomationReference(decoded); !reference {
			return value, true
		}
		items = []any{decoded}
	}
	held, seen := make([]any, 0, len(items)), map[string]bool{}
	for _, item := range items {
		if item == nil || item == "" {
			continue // what a formula gives for none, as a list's place past its end
		}
		id, name := "", ""
		if text, plain := item.(string); plain {
			id = text
		} else if referenced, reference := interactiveAutomationReference(item); reference {
			if referenced.Kind != kind {
				return nil, false
			}
			id, name = referenced.ID, referenced.Name
			item = id
		}
		// A person kept by name since a move or an import keeps the name with them.
		if kind == "person" && name != "" && validImportedPeopleSourceID(id) {
			item = map[string]any{"id": id, "userId": id, "displayName": name, "email": nil}
		}
		if id != "" && seen[id] {
			continue
		}
		seen[id], held = true, append(held, item)
	}
	encoded, err := json.Marshal(held)
	return encoded, err == nil
}

// interactiveAutomationReference is the page or person a formula's value names.
func interactiveAutomationReference(value any) (databaseFormulaReference, bool) {
	object, _ := value.(map[string]any)
	kind, _ := object["kind"].(string)
	id, _ := object["id"].(string)
	name, _ := object["name"].(string)
	return databaseFormulaReference{Kind: kind, ID: id, Name: name}, kind != "" && id != ""
}
