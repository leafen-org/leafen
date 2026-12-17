package app

import (
	"encoding/json"
	"errors"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// For a while a person's sidebar started with two shortcuts under Home, a new
// page at the top of the private pages (key "new-page") and the library (key
// "library"), handed out with the layout until the person kept one of their
// own. A list now starts with Home and its sections alone, and those two go
// from the layouts that kept them as they came, here, once: one the person
// renamed or pointed elsewhere stays, as does every shortcut the person
// added (theirs have keys of their own) and the order of the rest.
//
// A layout that loses them is kept at a later revision, so a screen still
// holding the old one is refused its next change and reads the layout again
// rather than putting them back (keepSidebarLayout).

const (
	sidebarRetiredNewPageShortcutKey = "new-page"
	sidebarRetiredLibraryShortcutKey = "library"
)

// sidebarRetiredDefaultShortcut is one of the two as it was handed out:
// its key and kind, with no name, page, place to open or database of its own.
func sidebarRetiredDefaultShortcut(raw json.RawMessage) bool {
	shortcut := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &shortcut) != nil {
		return false
	}
	// A field null or empty is one the person never set.
	empty := func(field string) bool {
		words := ""
		return json.Unmarshal(shortcut[field], &words) == nil && words == ""
	}
	key, kind := "", ""
	if json.Unmarshal(shortcut["key"], &key) != nil || json.Unmarshal(shortcut["kind"], &kind) != nil {
		return false
	}
	if !(key == sidebarRetiredNewPageShortcutKey && kind == "new_page") && !(key == sidebarRetiredLibraryShortcutKey && kind == "library") {
		return false
	}
	for field := range shortcut {
		switch field {
		case "key", "kind":
		case "name", "pageId", "openIn", "dataSourceId", "viewId", "templateId":
			if !empty(field) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func letGoOfSidebarDefaultShortcuts(app core.App) error {
	rows := []struct {
		OwnerID     string `db:"owner_id"`
		WorkspaceID string `db:"workspace_id"`
		Layout      string `db:"layout"`
		UpdatedAt   int64  `db:"updated_at"`
	}{}
	// Only a layout naming one of the two keys can hold them.
	if err := app.DB().NewQuery(`
		SELECT [[owner_id]], [[workspace_id]], [[layout]], [[updated_at]] FROM {{leafen_sidebar_layouts}}
		WHERE json_valid([[layout]]) AND json_type([[layout]], '$.shortcuts') = 'array'
			AND ([[layout]] LIKE '%"new-page"%' OR [[layout]] LIKE '%"library"%')
	`).All(&rows); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	for _, row := range rows {
		layout := map[string]json.RawMessage{}
		shortcuts := []json.RawMessage{}
		if json.Unmarshal([]byte(row.Layout), &layout) != nil || json.Unmarshal(layout["shortcuts"], &shortcuts) != nil {
			continue
		}
		kept := make([]json.RawMessage, 0, len(shortcuts))
		for _, shortcut := range shortcuts {
			if !sidebarRetiredDefaultShortcut(shortcut) {
				kept = append(kept, shortcut)
			}
		}
		if len(kept) == len(shortcuts) {
			continue
		}
		// The layout's other parts stay as they are written; with none left
		// the shortcuts go, as from a layout kept without any.
		params := dbx.Params{"revision": max(now, row.UpdatedAt+1), "owner": row.OwnerID, "workspace": row.WorkspaceID, "was": row.UpdatedAt}
		statement := `json_remove([[layout]], '$.shortcuts')`
		if len(kept) > 0 {
			encoded, err := json.Marshal(kept)
			if err != nil {
				return err
			}
			statement, params["kept"] = `json_set([[layout]], '$.shortcuts', json({:kept}))`, string(encoded)
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_sidebar_layouts}} SET [[layout]] = ` + statement + `, [[updated_at]] = {:revision}
			WHERE [[owner_id]] = {:owner} AND [[workspace_id]] = {:workspace} AND [[updated_at]] = {:was}
		`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return validateSidebarDefaultShortcutsLetGo(app)
}

// validateSidebarDefaultShortcutsLetGo is its check: the layouts' table it
// reads and writes is there.
func validateSidebarDefaultShortcutsLetGo(app core.App) error {
	if !app.HasTable("leafen_sidebar_layouts") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": leafen_sidebar_layouts is missing")
	}
	return nil
}
