package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The reads that hold settings, each putting them as its reader reads them
// (settings_as_shown.go).

// graphItemSettingsAsShown puts the settings the graph of a page holds — its
// buttons' steps, its databases' properties and views — as its reader reads
// them.
func graphItemSettingsAsShown(app core.App, readerID, pageID string, items []graphReadItem) error {
	sight := newSettingsSight(app, readerID)
	var err error
	for _, item := range items {
		switch item.Kind {
		case graphReadKindBlock:
			_, err = sight.block(pageID, item.Value)
		case graphReadKindProperty:
			config, _ := item.Value["config"].(map[string]any)
			_, err = sight.propertyConfig(mapString(item.Value, "dataSourceId"), mapString(item.Value, "id"), mapString(item.Value, "type"), config)
		case graphReadKindView:
			err = sight.view(item.Value)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// rowPageSettingsAsShown puts the settings a database page's read holds — its
// properties' and its body's buttons' — as its reader reads them.
func rowPageSettingsAsShown(app core.App, readerID string, page *databaseRowPageSnapshot) error {
	sight := newSettingsSight(app, readerID)
	sight.values.pages = []string{page.Row.ID}
	var err error
	for index, property := range page.Properties {
		if page.Properties[index].Config, err = sight.rawPropertyConfig(page.Row.DataSourceID, property.ID, property.Type, property.Config); err != nil {
			return err
		}
	}
	for index, block := range page.Body {
		if page.Body[index].Content, err = sight.rawBlock(page.Row.ID, block.Type, block.Content); err != nil {
			return err
		}
	}
	return nil
}

// pageHistorySettingsAsShown puts the settings a version of the page pageID
// holds as its reader reads them now.
func pageHistorySettingsAsShown(app core.App, readerID, pageID string, version *pageHistorySnapshotResponse) error {
	sight := newSettingsSight(app, readerID)
	var err error
	for index, block := range version.Blocks {
		if version.Blocks[index].Content, err = sight.rawBlock(pageID, block.Type, block.Content); err != nil {
			return err
		}
	}
	for _, database := range version.databaseTables() {
		for index, property := range database.Properties {
			if database.Properties[index].Config, err = sight.rawPropertyConfig(database.DataSourceID, property.ID, property.Type, property.Config); err != nil {
				return err
			}
		}
		for index, view := range database.Views {
			source := firstNonempty(view.DataSourceID, database.DataSourceID)
			if database.Views[index].Display, _, _, err = sight.viewConfig(source, view.Display); err != nil {
				return err
			}
		}
	}
	return nil
}

// shownProperties are those of some properties that show the reader.
func shownProperties[T any](app core.App, readerID string, properties []T, id func(T) string) ([]T, error) {
	shown, sight := make([]T, 0, len(properties)), newDatabaseValueSight(app, readerID)
	for _, property := range properties {
		if is, err := sight.property(id(property)); err != nil {
			return nil, err
		} else if is.Named {
			shown = append(shown, property)
		}
	}
	return shown, nil
}
