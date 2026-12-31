package app

import (
	"bytes"
	"encoding/json"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/bringin"
)

// The answers that hold what a page keeps, with what of it came in shut as
// their reader is told it (heldSight): a page's graph, a database page, a
// template's body, a database's automations and a published page.

// heldItemsAsRead puts what of a page's graph names a held thing as readerID
// reads it: an open thing as it was, another with where it goes.
func heldItemsAsRead(app core.App, readerID, workspaceID, pageID string, items []graphReadItem) error {
	sight, settings := newHeldSight(app, workspaceID), (*settingsSight)(nil)
	named := []any{}
	for _, item := range items {
		if value := heldItemValue(item); value != nil {
			named = append(named, value)
		}
	}
	if sight.learn(named); sight.failed != nil || len(sight.things) == 0 {
		return sight.failed
	}
	settings = newSettingsSight(app, readerID)
	for _, item := range items {
		value := heldItemValue(item)
		if value == nil {
			continue
		}
		edits, err := settings.changesSteps(stepsPlace{pageID: pageID, dataSourceID: heldItemSource(item)})
		if err != nil {
			return err
		}
		sight.within(value, edits)
	}
	return nil
}

// heldItemValue is what of a graph's item may name a held thing.
func heldItemValue(item graphReadItem) map[string]any {
	switch item.Kind {
	case graphReadKindBlock:
		content, _ := item.Value["content"].(map[string]any)
		return content
	case graphReadKindProperty:
		if item.Value["type"] == graphValueTypeButton {
			config, _ := item.Value["config"].(map[string]any)
			return config
		}
	}
	return nil
}

func heldItemSource(item graphReadItem) string {
	if item.Kind == graphReadKindProperty {
		return mapString(item.Value, "dataSourceId")
	}
	return ""
}

// heldRowPageAsRead is heldItemsAsRead for a database page.
func heldRowPageAsRead(app core.App, readerID, rowID string, page *databaseRowPageSnapshot) error {
	sight, settings := newHeldSight(app, page.WorkspaceID), newSettingsSight(app, readerID)
	for index, block := range page.Body {
		if !holdsHeld(block.Content) {
			continue
		}
		edits, err := settings.changesSteps(stepsPlace{pageID: rowID})
		if err != nil {
			return err
		}
		page.Body[index].Content = sight.raw(block.Content, edits)
	}
	for index, property := range page.Properties {
		if property.Type != graphValueTypeButton || !holdsHeld(property.Config) {
			continue
		}
		edits, err := settings.changesSteps(stepsPlace{dataSourceID: page.Row.DataSourceID})
		if err != nil {
			return err
		}
		page.Properties[index].Config = sight.raw(property.Config, edits)
	}
	return sight.failed
}

// heldBlocksAsRead is heldItemsAsRead for the blocks of a template's body.
func heldBlocksAsRead(app core.App, readerID, workspaceID, pageID string, blocks []map[string]any) error {
	sight, settings := newHeldSight(app, workspaceID), newSettingsSight(app, readerID)
	for _, block := range blocks {
		content, _ := block["content"].(map[string]any)
		named := map[string]struct{}{}
		if heldIDsIn(content, named); len(named) == 0 {
			continue
		}
		edits, err := settings.changesSteps(stepsPlace{pageID: pageID})
		if err != nil {
			return err
		}
		sight.content(content, edits)
	}
	return sight.failed
}

// heldAutomationAsRead puts an automation's steps as who may change it reads
// them; who may not is told their kinds alone (settings_sending_steps.go).
func heldAutomationAsRead(app core.App, settings *settingsSight, automation *databaseAutomationDefinitionResponse) error {
	if settings == nil || !holdsHeld(automation.ActionDocument) {
		return nil
	}
	edits, err := settings.changesSteps(stepsPlace{dataSourceID: automation.DatabaseID, automation: true})
	if err != nil {
		return err
	}
	sight := newHeldSight(app, automation.WorkspaceID)
	automation.ActionDocument = sight.raw(automation.ActionDocument, edits)
	return sight.failed
}

// heldItemsAsPublic puts a published page's as its visitors are told it: an
// open screen as it was, and another as the name of its site, with nothing to
// open it by.
func heldItemsAsPublic(app core.App, workspaceID string, items []graphReadItem) error {
	sight := newHeldSight(app, workspaceID)
	named := []any{}
	for _, item := range items {
		if value := heldItemValue(item); value != nil {
			named = append(named, value)
		}
	}
	if sight.learn(named); sight.failed != nil || len(sight.things) == 0 {
		return sight.failed
	}
	for _, item := range items {
		if value := heldItemValue(item); value != nil && sight.within(value, false) {
			withoutHeldIDs(value)
		}
	}
	return nil
}

// withoutHeldIDs takes the IDs out of what visitors are told, and what an
// open thing is known by.
func withoutHeldIDs(value any) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			withoutHeldIDs(item)
		}
	case map[string]any:
		if held, ok := typed[heldKey].(map[string]any); ok {
			if held["state"] == string(bringin.HeldOpen) {
				delete(typed, heldKey)
			} else {
				delete(held, "id")
			}
		}
		for key, item := range typed {
			if key != heldKey {
				withoutHeldIDs(item)
			}
		}
	}
}

// holdsHeld is whether stored JSON may name a held thing.
func holdsHeld(raw json.RawMessage) bool { return bytes.Contains(raw, heldMark) }
