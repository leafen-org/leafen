package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// A database's settings name its rows by more than the fields made for them
// (pageDuplicationDatabaseReferenceKind): a condition on a relation holds the
// pages it asks for as its value, whichever filter it is in, and a view
// grouped by a relation orders, hides and folds its groups by keys that name
// a page. A copied view went on asking for the first database's pages: a page
// copied with two tables in it, one filtered by what it relates to in the
// other, held a table that showed nothing, as its links led to the copies.
//
// As a button's steps are (page_duplication_button_steps.go), such a value is
// read by the ID itself, among the rows the copy took; one it didn't take
// stays named as it was.

// settingRowNamed is what stands before the ID a value or a group's key may
// name a row by, and the ID, "" for one that names none.
func settingRowNamed(value string) (string, string) {
	prefix, id, grouped := workspaceGroupKeyNamed(value)
	if !grouped {
		id = value
	}
	if !workspaceImportArchiveIDShaped(id) {
		return "", ""
	}
	return prefix, id
}

func collectSettingRows(value any, ids map[string]struct{}) {
	switch typed := value.(type) {
	case string:
		if _, id := settingRowNamed(typed); id != "" {
			ids[id] = struct{}{}
		}
	case []any:
		for _, child := range typed {
			collectSettingRows(child, ids)
		}
	case map[string]any:
		for key, child := range typed {
			collectSettingRows(key, ids)
			collectSettingRows(child, ids)
		}
	}
}

func renameSettingRows(value any, copies map[string]string) any {
	switch typed := value.(type) {
	case string:
		if prefix, id := settingRowNamed(typed); copies[id] != "" {
			return prefix + copies[id]
		}
	case []any:
		for index, child := range typed {
			typed[index] = renameSettingRows(child, copies)
		}
	case map[string]any:
		renamed := map[string]any{}
		for key, child := range typed {
			typed[key] = renameSettingRows(child, copies)
			if prefix, id := settingRowNamed(key); copies[id] != "" {
				renamed[prefix+copies[id]] = typed[key]
				delete(typed, key)
			}
		}
		for key, child := range renamed {
			typed[key] = child
		}
	}
	return value
}

// nameCopiedSettingRows points the rows the records' settings name by their
// ID at the copies a job made of them.
func nameCopiedSettingRows(app core.App, jobID string, records []map[string]any) error {
	ids := map[string]struct{}{}
	for _, record := range records {
		collectSettingRows(record, ids)
	}
	if len(ids) == 0 {
		return nil
	}
	copies, err := pageDuplicationReferenceMappings(app, jobID, "row", referenceIDs(ids))
	if err != nil || len(copies) == 0 {
		return err
	}
	for _, record := range records {
		renameSettingRows(record, copies)
	}
	return nil
}
