package app

import (
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Whether a database shows its data source's title over its tabs is one
// setting of the database, not of each of its views: hiding or showing it
// from one tab, the title or any view's settings changes every tab of that
// database and no other — a linked database of the same source keeps its own
// — and a view added takes it. Leafen keeps it on each view
// (showDataSourceTitle false where hidden), as the web does
// (web/src/lib/databaseTitleSetting.ts): an agent's change of it on one view
// is written to every tab of the view's database, and a tab made through MCP
// or the API takes its database's (notionPlacedTabOperations).

// databaseViewTitleShown is whether a view's settings show its source's
// title, which they do until set not to.
func databaseViewTitleShown(config string) bool {
	setting := struct {
		Shows *bool `json:"showDataSourceTitle"`
	}{}
	return json.Unmarshal([]byte(config), &setting) != nil || setting.Shows == nil || *setting.Shows
}

// databaseViewConfigTitled is a view's settings showing its source's title
// or not; shown is how a view starts, so it is left unset.
func databaseViewConfigTitled(raw json.RawMessage, shown bool) (json.RawMessage, error) {
	config := map[string]any{}
	if err := json.Unmarshal(raw, &config); err != nil {
		return nil, err
	}
	if config == nil {
		config = map[string]any{}
	}
	delete(config, "showDataSourceTitle")
	if !shown {
		config["showDataSourceTitle"] = false
	}
	return json.Marshal(config)
}

// databaseTabsTitled are the settings each of tabs takes to show its
// source's title or not, by its ID, for those not doing so yet.
func databaseTabsTitled(tabs []notionViewLocation, shown bool) (map[string]json.RawMessage, error) {
	titled := map[string]json.RawMessage{}
	for _, tab := range tabs {
		if databaseViewTitleShown(tab.Config) == shown {
			continue
		}
		config, err := databaseViewConfigTitled(json.RawMessage(tab.Config), shown)
		if err != nil {
			return nil, err
		}
		titled[tab.ID] = config
	}
	return titled, nil
}

// databaseNewTabTitled is a new tab of a database with tabs: given a title
// setting, that setting, with the settings each other tab takes to follow
// it; else its database's, that of the first tab. A database with no tab yet
// leaves it as made.
func databaseNewTabTitled(
	created graphDatabaseView, tabs []notionViewLocation, given *bool,
) (graphDatabaseView, map[string]json.RawMessage, error) {
	if len(tabs) == 0 && given == nil {
		return created, nil, nil
	}
	shown := given != nil && *given
	if given == nil {
		shown = databaseViewTitleShown(tabs[0].Config)
	}
	config, err := databaseViewConfigTitled(created.Config, shown)
	if err != nil {
		return created, nil, err
	}
	created.Config = config
	if given == nil {
		return created, nil, nil
	}
	titled, err := databaseTabsTitled(tabs, shown)
	return created, titled, err
}

var errDatabaseTabsTooMany = errors.New("the view's databases hold more tabs than one change writes")

// databaseTabsOfView are the tabs, in order, of each database the view is a
// tab of: those of its own database and the linked database owning it.
func databaseTabsOfView(app core.App, workspaceID, viewID string) ([]notionViewLocation, error) {
	tabs := []notionViewLocation{}
	if err := app.DB().NewQuery(notionViewTabSelect + `
		AND [[membership]].[[container_id]] IN (
			SELECT [[container_id]] FROM {{leafen_database_container_views}}
			WHERE [[view_id]] = {:viewId} AND [[workspace_id]] = {:workspaceId}
		)
		ORDER BY [[membership]].[[container_id]], [[membership]].[[position]], [[view]].[[id]]
		LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "viewId": viewID, "limit": maxGraphMutationOperations + 1,
	}).All(&tabs); err != nil {
		return nil, err
	}
	if len(tabs) > maxGraphMutationOperations {
		return nil, errDatabaseTabsTooMany
	}
	kept := tabs[:0]
	for _, tab := range tabs {
		if dashboardWidgetOwner([]byte(tab.Config)) == "" {
			kept = append(kept, tab)
		}
	}
	return kept, nil
}

// databaseTitleOperations are the writes giving every other tab of the
// view's databases the title setting it now has, on the page it is on.
func databaseTitleOperations(app core.App, workspaceID, pageID, viewID string, shown bool) ([]graphOperation, error) {
	tabs, err := databaseTabsOfView(app, workspaceID, viewID)
	if err != nil {
		return nil, err
	}
	titled, err := databaseTabsTitled(tabs, shown)
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{}
	for _, tab := range tabs {
		if config, ok := titled[tab.ID]; ok && tab.ID != viewID && tab.PageID == pageID {
			operations = append(operations, notionViewOperation(tab, tab.Name, tab.Position, config))
			delete(titled, tab.ID)
		}
	}
	return operations, nil
}

// mcpViewTitled is a view's settings as an agent's update leaves them,
// showing its source's title as shown says where it says, with the writes
// giving every other tab of its database the same (databaseTitleOperations).
func mcpViewTitled(
	app core.App, view mcpViewLocation, config json.RawMessage, shown *bool,
) (json.RawMessage, []graphOperation, error) {
	if shown == nil {
		return config, nil, nil
	}
	config, err := mcpViewWithTitleShown(config, *shown)
	if err != nil {
		return nil, nil, err
	}
	operations, err := databaseTitleOperations(app, view.WorkspaceID, view.PageID, view.ID, *shown)
	if err != nil {
		return nil, nil, failedBecause(errMCPToolFailed, err)
	}
	return config, operations, nil
}
