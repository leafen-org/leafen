package app

import (
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A view goes while its database keeps another: the next of its source, or,
// the last of its source, a view of another one. The source stays in the
// database then, with its rows and no view, until a new view shows it or it
// goes to the trash. The database's only view stays, the database going
// instead. The API, an agent and the web's tabs (databaseViewDeletion.tsx)
// say the same.

const notionViewKeepsOneMessage = "The last view of a database can't be deleted. Delete the database instead."

var errNotionViewKeepsOne = errors.New(notionViewKeepsOneMessage)

// notionViewDeleteOperations are the changes that remove a view, the API's
// and MCP's alike: a widget leaves its dashboard's rows, not being one of the
// database's tabs; a tab leaves a database that keeps another, which it shows
// next if it showed this one.
func notionViewDeleteOperations(app core.App, location notionViewLocation) ([]graphOperation, error) {
	if dashboardID := dashboardWidgetOwner([]byte(location.Config)); dashboardID != "" {
		return notionWidgetDeleteOperations(app, location, dashboardID)
	}
	next, err := notionTabAfter(app, location)
	if err != nil {
		return nil, err
	}
	operations := []graphOperation{{Kind: graphOperationKindDeleteView, ViewDeletion: &graphDatabaseDelete{ID: location.ID}}}
	shown, err := notionDatabaseBlockShowing(app, location.ContainerID, next.ID, location.ID)
	if err != nil {
		return nil, err
	}
	if shown != nil {
		operations = append(operations, *shown)
	}
	return operations, nil
}

// notionTabAfter is the tab a database shows once the one at location is
// gone: the next of its source, else its first. Dashboards and views waiting
// for their source alone leave none, a block of them only showing views with
// no source of its own (database_view_block.go), where the last view's
// source would be found nowhere.
func notionTabAfter(app core.App, location notionViewLocation) (notionViewLocation, error) {
	tabs, err := notionDatabaseTabs(app, location.WorkspaceID, location.ContainerID)
	if err != nil {
		return notionViewLocation{}, err
	}
	gone, err := databaseSourcesTrashedWithViews(app, location.ContainerID)
	if err != nil {
		return notionViewLocation{}, err
	}
	tabs = slices.DeleteFunc(tabs, func(tab notionViewLocation) bool {
		return tab.ID == location.ID || tab.OwnContainer == "" && slices.Contains(gone, tab.DataSourceID)
	})
	if index := slices.IndexFunc(tabs, func(tab notionViewLocation) bool { return tab.DataSourceID == location.DataSourceID }); index >= 0 {
		return tabs[index], nil
	}
	if !slices.ContainsFunc(tabs, notionTabShowsSource) {
		return notionViewLocation{}, errNotionViewKeepsOne
	}
	return tabs[0], nil
}

// notionTabShowsSource is whether a tab shows a source as its own: not a
// dashboard, nor a view waiting for its source.
func notionTabShowsSource(tab notionViewLocation) bool {
	config := struct {
		LinkPending bool `json:"linkPending"`
	}{}
	return tab.Type != graphViewTypeDashboard && (json.Unmarshal([]byte(tab.Config), &config) != nil || !config.LinkPending)
}
