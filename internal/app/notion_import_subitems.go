package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Sub-items in Notion are a database's own: turned on, its rows nest by a
// two-way relation to itself, one side of which is the Parent item. Which
// relation that is, Notion's API doesn't say; how an import tells it is
// notion_import_subitem_pair.go's. An imported database whose views show
// sub-items turns Leafen's sub-items on by it, and its rows nest under the
// rows their Parent item names. A database whose relation can't be told keeps
// its rows side by side, and each view that would have shown them nested says
// so in the import's report.
//
// How a view orders them is notion_import_subitem_order.go's.

// notionImportShowsSubitemsNested reports whether a view of rows, as Leafen
// keeps it, shows sub-items under their parents once its data source has them
// on: any that doesn't say it shows them flat, or not at all.
func notionImportShowsSubitemsNested(viewType string, config map[string]any) bool {
	if _, ordered := notionImportManualOrderViews[viewType]; !ordered && viewType != graphViewTypeTimeline {
		return false
	}
	subtasks, _ := config["subtasks"].(map[string]any)
	mode, _ := subtasks["displayMode"].(string)
	return mode != "disabled" && mode != "flattened"
}

// knowSubitems has a data source's converter know its sub-items: the relation
// they nest by, told by the names the source gives its properties and by what
// its views say, and whether they are on.
func (linker *notionImportLinker) knowSubitems(converter *notionImportViewConverter, dataSourceKey, dataSourceID string, names map[string]string) error {
	said, err := linker.subitemsSaid(dataSourceKey)
	if err != nil {
		return err
	}
	if err := linker.tellSubitemPair(converter, said, dataSourceKey, dataSourceID, names); err != nil { // notion_import_subitem_pair.go
		return err
	}
	if err := linker.takeBundleSubitems(converter, &said, dataSourceID); err != nil { // notion_bundle_subitems.go
		return err
	}
	if unread := converter.subitemsUnread; unread != nil {
		unread.subitemsNest = unread.subitems != nil && said.nested
	}
	if err := linker.settleUnsaidSubitems(converter, &said, dataSourceKey, dataSourceID, names); err != nil { // notion_import_subitems_unsaid.go
		return err
	}
	return linker.subitemsNest(converter, said, dataSourceID)
}

// subitemsNest finds out whether a data source's sub-items are on once its
// views are made: a view of it this run makes shows them nested (said), or a
// run before turned them on and nobody turned them off since.
func (linker *notionImportLinker) subitemsNest(converter *notionImportViewConverter, said notionImportSubitemsSaid, dataSourceID string) error {
	if converter.subitems == nil {
		return nil
	}
	pair, settled, err := notionImportSubitemsOn(linker.app, dataSourceID)
	if err != nil {
		return err
	}
	if settled {
		if pair != nil && pair.Parent != converter.subitems.Parent {
			converter.subitemsNest, err = linker.subitemsOnByEarlier(converter, *pair)
			return err
		}
		converter.subitemsNest = pair != nil
		return nil
	}
	converter.subitemsNest = said.nested
	return nil
}

// notionImportSubitemsOn is the pair a data source's sub-items are on by, none
// while they are off, and whether they were ever turned on: once they were,
// off is a person's doing.
func notionImportSubitemsOn(app core.App, dataSourceID string) (*databaseSubitemPair, bool, error) {
	stored := ""
	err := app.DB().NewQuery(`SELECT COALESCE([[subitems_json]], '') FROM {{leafen_database_task_features}} WHERE [[data_source_id]] = {:source}`).
		Bind(dbx.Params{"source": dataSourceID}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var on *struct {
		Enabled  bool   `json:"enabled"`
		Parent   string `json:"parentPropertyId"`
		Children string `json:"subitemsPropertyId"`
	}
	if json.Unmarshal([]byte(stored), &on) != nil || on == nil {
		return nil, false, nil
	}
	if !on.Enabled || on.Parent == "" {
		return nil, true, nil
	}
	return &databaseSubitemPair{Parent: on.Parent, Children: on.Children}, true, nil
}

// subtasks reads how a view shows sub-items, pointed at the imported
// relation and toggle column. A view that shows them nested or hidden on a
// database with no relation to nest them by sets them aside, said in the
// report; one that has them nest asks for them on (subitemsOn).
func (converter *notionImportViewConverter) subtasks(value any, reasons notionImportViewReasons) (any, bool) {
	subtasks, _ := value.(map[string]any)
	if subtasks == nil {
		return nil, false
	}
	if mode, _ := subtasks["display_mode"].(string); !converter.lacks(1) && mode != "disabled" && mode != "flattened" {
		scope, _ := subtasks["filter_scope"].(string)
		switch {
		case converter.subitems != nil:
			converter.subitemsShown = true
		case mode == "" && subtasks["property_id"] == nil && (converter.lacks(2) && subtasks["toggle_column_id"] == nil ||
			!converter.lacks(2) && !notionImportSubitemsSurelyOn(mode, scope)):
			// Only which of them a filter goes by, or where their toggle stands,
			// as any table changed on the screen says (notion_view_set_fields.go):
			// with none to nest there is nothing to set aside.
			return nil, false
		case converter.subitemsOff:
			// Off there, how a view would show them stands as it stood.
		case subtasks["property_id"] == nil:
			// One naming its relation keeps it as the views API does.
			reason := notionImportIssueViewSettingOmitted
			if converter.subitemsUntold {
				reason = notionImportIssueViewSubitemsRelationUnknown
			}
			reasons.drop("subtasks", reason, value)
			return nil, false
		}
	}
	// Each field as Notion's API keeps it, alone too (applyOfficialViewSubtasks).
	result := map[string]any{}
	for _, field := range []string{"display_mode", "filter_scope"} {
		if subtasks[field] != nil {
			result[field] = subtasks[field]
		}
	}
	for _, field := range []string{"property_id", "toggle_column_id"} {
		if subtasks[field] == nil {
			continue
		}
		id, keep := converter.propertySetting(subtasks[field], reasons, nil)
		if !keep {
			return nil, false
		}
		result[field] = id
	}
	return result, len(result) > 0
}

// subitemsOn turns on the sub-items a view of the data source shows nested,
// by the relation that nests them (notion_import_subitem_pair.go), unless they
// are on already or a person turned them off, and puts each row under the row its Parent item names, as
// turning them on on the screen does (renestDatabaseSubitems).
func (linker *notionImportLinker) subitemsOn(converter *notionImportViewConverter, dataSourceID string) error {
	if !converter.subitemsShown || converter.subitems == nil {
		return nil
	}
	pageID, err := linker.dataSourcePage(dataSourceID)
	if err != nil || pageID == "" {
		return err
	}
	pair := *converter.subitems
	current, settled, err := notionImportSubitemsOn(linker.app, dataSourceID)
	switch {
	case err != nil:
		return err
	case current != nil && current.Parent != pair.Parent:
		// Turned on another way, they stay so, unless an earlier version's
		// import turned them on by a relation this one tells apart.
		if earlier, err := linker.subitemsOnByEarlier(converter, *current); err != nil || !earlier {
			return err
		} else if err := linker.turnSubitemsOn(dataSourceID, pageID, pair); err != nil {
			return err
		}
	case current == nil && settled:
		// Turned off since: they stay so.
		return nil
	case current == nil:
		if err := linker.turnSubitemsOn(dataSourceID, pageID, pair); err != nil {
			return err
		}
	}
	// On already — by an earlier view, or a run before — rows that came since
	// nest by the same relation.
	return linker.nestSubitems(dataSourceID, pageID, pair)
}

// nestSubitems puts each row of a data source whose sub-items are on by the
// pair under the row its Parent item names.
func (linker *notionImportLinker) nestSubitems(dataSourceID, pageID string, pair databaseSubitemPair) error {
	moves, err := databaseSubitemRenests(linker.app, dataSourceID, pair)
	if err != nil || len(moves) == 0 {
		return err
	}
	writes := newDatabaseRowWrites(linker.app, linker.payload.AuthorityOwnerID, nil)
	for _, rowID := range slices.Sorted(maps.Keys(moves)) {
		row, found, err := writes.row(dataSourceID, rowID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		row.SubitemParentID = nil
		if parent := moves[rowID].parent; parent != "" {
			row.SubitemParentID = &parent
		}
	}
	batch, err := loadStructuralMutationBatch(linker.app, pageID, linker.documents)
	if err != nil {
		return err
	}
	return applyNotionGraphOperationsWith(linker.app, batch, linker.payload.AuthorityOwnerID, linker.job.WorkspaceID, pageID,
		linker.job.Owner, writes.operations, notionGraphApplyReferences{})
}

// turnSubitemsOn turns a data source's sub-items on by the pair, as its
// settings turn them on (configureDatabaseToolbarTaskFeatures), keeping its
// dependencies as they are.
func (linker *notionImportLinker) turnSubitemsOn(dataSourceID, pageID string, pair databaseSubitemPair) error {
	dependencies := "null"
	if err := linker.app.DB().NewQuery(`SELECT COALESCE([[dependencies_json]], 'null') FROM {{leafen_database_task_features}}
		WHERE [[data_source_id]] = {:source}`).Bind(dbx.Params{"source": dataSourceID}).Row(&dependencies); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	subitems, err := json.Marshal(map[string]any{"enabled": true, "parentPropertyId": pair.Parent, "subitemsPropertyId": pair.Children})
	if err != nil {
		return err
	}
	revision, err := databaseToolbarConfigurationRevision(linker.app, dataSourceID)
	if err != nil {
		return err
	}
	authority := databaseToolbarConfigAuthority{
		OwnerID: linker.payload.AuthorityOwnerID, WorkspaceID: linker.job.WorkspaceID, PageID: pageID, DataSourceID: dataSourceID,
	}
	operation := databaseToolbarConfigMutationOperation{ExpectedRevision: &revision, TaskFeatures: &databaseToolbarTaskFeatureWire{
		Subitems: subitems, Dependencies: json.RawMessage(dependencies),
	}}
	return configureDatabaseToolbarTaskFeatures(linker.app, authority, operation, &databaseToolbarMutationState{ActorID: linker.job.Owner})
}

// subitemPairHidden hides the Parent item and Sub-items turning sub-items on
// made, in a view that shows sub-items, whether it says how or not, and lists
// no properties of its own, as Leafen's own views hide them once sub-items
// are on (databaseViewsHidingProperties): the API gives such a view no list
// of its properties. A relation the database had, chosen to nest by instead,
// stays shown (seen 2026-12-23).
func (converter *notionImportViewConverter) subitemPairHidden(plan notionImportViewPlan, config map[string]any) {
	settings := map[string]json.RawMessage{}
	if converter.lacks(1) || converter.subitems == nil || len(plan.Configuration) > 0 && json.Unmarshal(plan.Configuration, &settings) != nil ||
		settings["properties"] != nil {
		return
	}
	says := len(settings["subtasks"]) > 0 && string(settings["subtasks"]) != "null"
	if !says && !(converter.subitemsNest && notionImportShowsSubitemsNested(plan.Type, config)) {
		return
	}
	hidden, _ := config["hiddenProperties"].([]any)
	for _, made := range converter.subitemsMade {
		for _, id := range []string{made.Parent, made.Children} {
			if !slices.Contains(hidden, any(id)) {
				hidden = append(hidden, id)
			}
		}
	}
	if len(hidden) > 0 {
		config["hiddenProperties"] = hidden
	}
}
