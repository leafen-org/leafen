package app

import (
	"database/sql"
	"encoding/json"
)

// workspaceImportArchiveSettingsThatRead are an archived view's or property's
// settings without those naming what the archive doesn't hold: a filter, a
// sort or a column on a property it lacks goes, and the others stay.
func workspaceImportArchiveSettingsThatRead(db *sql.DB, encoded string) (map[string]any, error) {
	value := struct {
		Config map[string]any `json:"config"`
	}{}
	if json.Unmarshal([]byte(encoded), &value) != nil {
		return map[string]any{}, nil
	}
	kept := map[string]any{}
	for key, child := range value.Config {
		setting, reads, err := workspaceImportArchiveSettingThatReads(db, key, child)
		if err != nil {
			return nil, err
		}
		if reads {
			kept[key] = setting
		}
	}
	return kept, nil
}

// workspaceImportArchiveSettingThatReads is one setting so, and whether any
// of it reads: a list keeps the entries that do, and an entry whose own name
// doesn't goes whole.
func workspaceImportArchiveSettingThatReads(db *sql.DB, field string, value any) (any, bool, error) {
	switch typed := value.(type) {
	case string:
		_, err := rewriteWorkspaceImportArchiveValue(db, field, typed)
		if err != nil && workspaceImportRefusal(err) == nil {
			return nil, false, err
		}
		return typed, err == nil, nil
	case []any:
		kept := []any{}
		for _, child := range typed {
			entry, reads, err := workspaceImportArchiveSettingThatReads(db, field, child)
			if err != nil {
				return nil, false, err
			}
			if reads {
				kept = append(kept, entry)
			}
		}
		return kept, true, nil
	case map[string]any:
		if workspaceImportArchiveActionFields[field] {
			return typed, true, nil
		}
		kept := map[string]any{}
		for key, child := range typed {
			entry, reads, err := workspaceImportArchiveSettingThatReads(db, key, child)
			if err != nil || !reads {
				return nil, false, err
			}
			kept[key] = entry
		}
		return kept, true, nil
	}
	return value, true, nil
}

// repairWorkspaceImportArchiveLinkedViews gives the staged views of a linked
// database the settings of theirs that read, and reports whether one lacked
// any.
func repairWorkspaceImportArchiveLinkedViews(db *sql.DB, views []workspaceImportArchiveLinkedView) (bool, error) {
	repaired := false
	for _, view := range views {
		if _, err := rewriteWorkspaceImportArchiveJSON(db, view.Value.Config); err == nil {
			continue
		} else if workspaceImportRefusal(err) == nil {
			return false, err
		}
		encoded, err := json.Marshal(map[string]json.RawMessage{"config": view.Value.Config})
		if err != nil {
			return false, workspaceImportInputError()
		}
		kept, err := workspaceImportArchiveSettingsThatRead(db, string(encoded))
		if err != nil {
			return false, err
		}
		if encoded, err = json.Marshal(kept); err != nil {
			return false, workspaceImportInputError()
		}
		if _, err := db.Exec(`UPDATE entities SET value_json = json_set(value_json, '$.config', json(?)) WHERE kind = ? AND source_id = ?`,
			string(encoded), workspaceExportItemView, view.SourceID); err != nil {
			return false, workspaceImportStorageError(err)
		}
		repaired = true
	}
	return repaired, nil
}
