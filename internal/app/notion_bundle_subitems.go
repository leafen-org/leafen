package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
)

// A bundle's sub-items are its database's own setting: whether they are on and
// the relation they nest by stand in the workspace the bundle went into. The
// API its pages are read through says neither (notion_import_subitem_pair.go),
// and an import from Notion tells them by the relation's name and by what the
// views say of them. A bundle moved so came with its rows side by side where
// its table's columns were never hidden, its view was a list, or its sub-items
// went by a relation of its own (2026-12-30), and with sub-items on where a
// relation only had such a name. So a move of a bundle takes the setting for
// the word of it, on or off, whatever its views show or hide.

// takeBundleSubitems has a converter go by the bundle's own setting, and what
// its views are taken to say with it; a move from Notion has none.
func (linker *notionImportLinker) takeBundleSubitems(converter *notionImportViewConverter, said *notionImportSubitemsSaid, dataSourceID string) error {
	kept, bundle, err := linker.bundleSubitemsOf()
	if err != nil || !bundle {
		return err
	}
	pair := kept[dataSourceID]
	// A view of a bundle that lists no properties hides none, the pair neither.
	converter.subitemsMade = nil
	converter.subitems, converter.subitemsUntold, converter.subitemsOff = pair, false, pair == nil
	converter.subitemsShown, said.nested, said.sure = pair != nil, pair != nil, pair != nil
	return nil
}

// bundleSubitemsOf reads once the pairs the bundle's data sources with their
// sub-items on nest by, by what each became here: a view names its data source
// by one key or another (notion_import_data_sources.go). One a side of whose
// pair didn't come has none, nor has one merged into another, whose own word
// goes (notion_migration_merge.go).
func (linker *notionImportLinker) bundleSubitemsOf() (map[string]*databaseSubitemPair, bool, error) {
	staging, err := notionBundleStagingID(linker.app, linker.payload.ConnectionID)
	if err != nil || staging == "" {
		return nil, false, err
	}
	if linker.bundleSubitems != nil {
		return linker.bundleSubitems, true, nil
	}
	names, err := newNotionBundleNames(linker.app, linker.job, linker.payload,
		notionBundleIDs{app: linker.app, connectionID: linker.payload.ConnectionID, stagingID: staging})
	if err != nil {
		return nil, true, err
	}
	defer names.close()
	stored := []struct {
		ID       string `db:"id"`
		Subitems string `db:"subitems"`
	}{}
	if err := linker.app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[features]].[[subitems_json]] AS [[subitems]] FROM {{leafen_data_sources}} AS [[source]]
		JOIN {{leafen_database_task_features}} AS [[features]] ON [[features]].[[data_source_id]] = [[source]].[[id]]
		WHERE [[source]].[[workspace_id]] = {:workspace} AND json_type([[features]].[[subitems_json]]) = 'object'
	`).Bind(dbx.Params{"workspace": staging}).All(&stored); err != nil {
		return nil, true, err
	}
	kept := map[string]*databaseSubitemPair{}
	for _, held := range stored {
		setting := struct {
			Enabled  bool   `json:"enabled"`
			Parent   string `json:"parentPropertyId"`
			Children string `json:"subitemsPropertyId"`
		}{}
		if json.Unmarshal([]byte(held.Subitems), &setting) != nil || !setting.Enabled {
			continue
		}
		source, err := names.source(held.ID)
		if err != nil {
			return nil, true, err
		}
		if _, merged := linker.run.mergeTarget(source.Database); merged || source.Native == "" {
			continue
		}
		pair := databaseSubitemPair{}
		for staged, here := range map[string]*string{setting.Parent: &pair.Parent, setting.Children: &pair.Children} {
			if staged == "" {
				continue
			}
			if *here, err = names.property(source, held.ID, staged); err != nil {
				return nil, true, err
			}
		}
		if pair.Parent != "" && pair.Children != "" {
			kept[source.Native] = &pair
		}
	}
	linker.bundleSubitems = kept
	return kept, true, nil
}

// notionBundleSubitemsOfRun is whether a database's sub-item setting here is
// the one this run turned on for its views (turnSubitemsOn): by the relation
// the bundle's go by. The bundle's own then takes its place, with all it says.
func notionBundleSubitemsOfRun(here string, bundle json.RawMessage) bool {
	pair := func(setting []byte) (string, bool) {
		read := struct {
			Enabled bool   `json:"enabled"`
			Parent  string `json:"parentPropertyId"`
		}{}
		return read.Parent, json.Unmarshal(setting, &read) == nil && read.Enabled && read.Parent != ""
	}
	parent, on := pair([]byte(here))
	other, there := pair(bundle)
	return on && there && parent == other
}
