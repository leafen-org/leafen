package app

import (
	"encoding/json"
	"strings"
)

// A data source request deletes an option on purpose by sending it, by its
// id or name, with "delete": true — Leafen's own, Notion's API having no
// such word: there an option left out goes, and the pages holding it lose
// it (measured 2026-11-26). Leafen refuses a change that leaves out an
// option pages hold (database_option_removal.go); one sent so is deleted,
// cleared from its pages as Notion clears it.

// takeNotionOptionDeletes takes the options a request's options send with
// "delete": true out of it (object's "options"), each found among the
// property's options (current) by its id or name, and gives them as the
// marks the change's check reads (databaseOptionDeleteKey).
func takeNotionOptionDeletes(propertyName string, object map[string]json.RawMessage, current map[string]any) ([]map[string]any, error) {
	encoded, present := object["options"]
	if !present {
		return nil, nil
	}
	items := []map[string]json.RawMessage{}
	if json.Unmarshal(encoded, &items) != nil {
		return nil, nil
	}
	existing, _ := current["options"].([]any)
	marks, kept := []map[string]any{}, make([]map[string]json.RawMessage, 0, len(items))
	for _, item := range items {
		deleted := false
		if json.Unmarshal(item[databaseOptionDeleteKey], &deleted) != nil || !deleted {
			delete(item, databaseOptionDeleteKey)
			kept = append(kept, item)
			continue
		}
		id, name := "", ""
		_ = json.Unmarshal(item["id"], &id)
		_ = json.Unmarshal(item["name"], &name)
		id, name = strings.TrimSpace(id), strings.TrimSpace(name)
		found := ""
		for _, raw := range existing {
			option, _ := raw.(map[string]any)
			heldID, _ := option["id"].(string)
			heldName, _ := option["name"].(string)
			if id != "" && notionOptionIDNames(heldID, id) || id == "" && name != "" && strings.EqualFold(strings.TrimSpace(heldName), name) {
				found = heldID
				break
			}
		}
		if found == "" {
			return nil, notionDatabaseRowPageRequestInvalid(
				"database property %q has no option %s to delete", propertyName, strconvQuoteJS(id+name))
		}
		marks = append(marks, map[string]any{"id": found, databaseOptionDeleteKey: true})
	}
	rest, err := json.Marshal(kept)
	if err != nil {
		return nil, err
	}
	object["options"] = rest
	return marks, nil
}

// withNotionOptionDeletes adds the deleted options' marks to the options a
// request gives.
func withNotionOptionDeletes(options []map[string]any, marks []map[string]any) []map[string]any {
	return append(options, marks...)
}

// notionDataSourceOptionsNamed tells whether a request's settings of a kind
// (raw) list its options, an empty list too.
func notionDataSourceOptionsNamed(raw json.RawMessage) bool {
	object := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &object) != nil {
		return false
	}
	_, named := object["options"]
	return named
}

// databaseOptionsLeftBehind marks deleted the options a column had (before)
// that a new status made of it by its type alone doesn't have (kept): its
// default options are what was asked for.
func databaseOptionsLeftBehind(before, kept []map[string]any) []map[string]any {
	stays := make(map[string]bool, len(kept))
	for _, option := range kept {
		id, _ := option["id"].(string)
		stays[id] = true
	}
	marks := []map[string]any{}
	for _, option := range before {
		if id, _ := option["id"].(string); id != "" && !stays[id] {
			marks = append(marks, map[string]any{"id": id, databaseOptionDeleteKey: true})
		}
	}
	return marks
}
